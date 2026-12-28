# ERD — `inquiry-service` (`db_inquiry`)

Rancangan database **Service 3: Inquiry & Negotiation Service + SMTP** untuk **AlKes Med**.  
Sumber skema utama: [`src/erd.dbml`](./src/erd.dbml).

> **Catatan Microservices:** kolom `hospital_id`, `equipment_id`, `sender_user_id`, dan `closed_by` berasal dari database service lain (`db_auth` & `db_equipment`), sehingga **sengaja tidak memakai Foreign Key lintas database**.

---

## 1. Visualisasi ERD

```mermaid
erDiagram
    inquiries ||--o{ inquiry_items : "has items"
    inquiries ||--o{ inquiry_offers : "has offers"
    inquiries ||--o{ email_logs : "has email logs"

    inquiries {
        uuid id PK
        uuid hospital_id "Dari JWT claim (db_auth)"
        varchar hospital_email "Snapshot email RS"
        varchar hospital_name "Snapshot nama RS"
        varchar status "PENDING | NEGOTIATING | DEAL | REJECTED | CANCELLED"
        bigint agreed_price "Nullable, terisi saat DEAL"
        text notes "Nullable"
        timestamp created_at
        timestamp updated_at
        uuid closed_by "Nullable, user_id penutup inquiry"
        timestamp closed_at "Nullable, waktu ditutup"
    }

    inquiry_items {
        uuid id PK
        uuid inquiry_id FK
        uuid equipment_id "Divalidasi ke Service 2 (db_equipment)"
        varchar equipment_name "Snapshot nama alat"
        bigint base_price "Snapshot harga dasar"
        int quantity
        varchar billing_cycle "MONTHLY | YEARLY"
        int duration "Jumlah bulan atau tahun"
    }

    inquiry_offers {
        uuid id PK
        uuid inquiry_id FK
        uuid sender_user_id "Dari JWT claim user_id"
        varchar sender_role "HOSPITAL | VENDOR_STAFF | VENDOR_ADMIN"
        bigint proposed_price
        text message "Nullable"
        timestamp created_at
    }

    email_logs {
        uuid id PK
        uuid inquiry_id FK
        varchar recipient_email
        varchar subject
        varchar status "SENT | FAILED"
        text email_error "Nullable, pesan error SMTP"
        timestamp created_at
    }
```

---

## 2. Penjelasan Tiap Tabel

### `inquiries` *(Tabel Induk — Header Pengajuan Sewa)*
Menyimpan identitas pengajuan sewa dari 1 rumah sakit dan status akhirnya. Data **tidak pernah dihapus** agar menjadi rekam jejak audit B2B.
- `id`: identitas unik pengajuan (`UUID`).
- `hospital_id`: ID RS penyewa dari JWT claim *(tanpa FK lintas DB)* — dipakai untuk **Anti-IDOR**.
- `hospital_email` & `hospital_name`: **snapshot** dari data RS saat pengajuan, supaya vendor tetap bisa mengirim notifikasi email SMTP dengan sapaan yang benar tanpa perlu memanggil Service 1 lagi.
- `status`: `PENDING` (baru diajukan), `NEGOTIATING` (sedang tawar-menawar), `DEAL` (sepakat), `REJECTED` (ditolak), `CANCELLED` (dibatalkan).
- `agreed_price`: harga akhir yang disepakati (`NULL` selama belum `DEAL`).
- `notes`: catatan tambahan opsional dari RS.
- `closed_by` & `closed_at`: mencatat siapa (`user_id`) dan kapan inquiry ditutup (`DEAL` / `REJECTED` / `CANCELLED`).

### `inquiry_items` *(Tabel Anak — Detail Alat dalam 1 Inquiry)*
Memungkinkan **1 pengajuan sewa berisi lebih dari 1 jenis alat** sekaligus (seperti `orders` + `order_items`).
- `inquiry_id`: FK ke `inquiries.id`.
- `equipment_id`: ID alat dari Service 2 *(divalidasi lewat HTTP, tanpa FK lintas DB)*.
- `equipment_name` & `base_price`: **snapshot** nama dan harga dasar alat saat pengajuan agar riwayat lama tidak ikut berubah jika katalog di Service 2 diperbarui.
- `quantity`, `billing_cycle` (`MONTHLY` / `YEARLY`), & `duration`: jumlah unit dan lama sewa yang nantinya dipakai Service 4 untuk *reserve* stok dan menyusun jadwal tagihan.

### `inquiry_offers` *(Tabel Anak — Riwayat Tawar-Menawar 2 Arah)*
Menyimpan setiap ronde penawaran harga / *counter-offer* antara `HOSPITAL`, `VENDOR_STAFF`, dan `VENDOR_ADMIN` tanpa saling menimpa tawaran sebelumnya.
- `inquiry_id`: FK ke `inquiries.id`.
- `sender_user_id` & `sender_role`: mencatat siapa pengirim tawaran dan perannya.
- `proposed_price`: nominal harga yang ditawarkan.
- `message`: alasan/catatan opsional pada tawaran tersebut.
- `created_at`: waktu tawaran dikirim.

### `email_logs` *(Tabel Anak — Audit Pengiriman Email SMTP)*
Mencatat hasil pengiriman **email notifikasi otomatis** oleh sistem (SMTP) untuk setiap inquiry (digunakan oleh `GET /api/v1/inquiries/:id/email-logs`).
- `inquiry_id`: FK ke `inquiries.id` agar log email selalu menempel pada pengajuan yang tepat.
- `recipient_email`: 1 alamat email tujuan (email RS atau email vendor).
- `subject`: judul email notifikasi.
- `status`: `SENT` (berhasil) atau `FAILED` (gagal).
- `email_error`: menyimpan pesan error SMTP jika `status = 'FAILED'` (`NULL` jika `SENT`).
- `created_at`: waktu percobaan pengiriman email.

---

## 3. Kode DBML (Sinkron dengan `src/erd.dbml`)

```dbml
enum status {
  PENDING
  NEGOTIATING
  DEAL
  REJECTED
  CANCELLED
}

table inquiries {
  id uuid [pk, not null]
  hospital_id uuid [not null]
  hospital_email varchar(255) [not null]
  hospital_name varchar(255) [not null]
  status varchar(255) [default: 'PENDING', not null]
  agreed_price bigint [null]
  notes text [null]
  created_at timestamp [default: `now()`, not null]
  updated_at timestamp [default: `now()`, not null]
  closed_by uuid [null]
  closed_at timestamp [null]
}

table inquiry_items {
  id uuid [pk, not null]
  inquiry_id uuid [ref: > inquiries.id, not null]
  equipment_id uuid [not null]
  equipment_name varchar(255) [not null]
  base_price bigint [not null]
  quantity int [not null]
  billing_cycle varchar(20) [not null]
  duration int [not null]
}

table inquiry_offers {
  id uuid [pk, not null]
  inquiry_id uuid [ref: > inquiries.id, not null]
  sender_user_id uuid [not null]
  sender_role varchar(30) [not null]
  proposed_price bigint [not null]
  message text [null]
  created_at timestamp [default: `now()`, not null]
}

table email_logs {
  id uuid [pk,  not null]
  inquiry_id uuid [ref: > inquiries.id, not null]
  recipient_email varchar(255) [not null]
  subject varchar(255) [not null]
  status varchar(30) [not null]
  email_error text [null]
  created_at timestamp [default: `now()`, not null]
}
```

---

## 4. Catatan Koordinasi Antar-Service
- **Service 1 (Auth):** samakan `JWT_SECRET`, algoritma `HS256`, dan claims (`user_id`, `role`, `hospital_id`, `is_verified`, plus `email` & `hospital_name`).
- **Service 2 (Equipment):** validasi setiap `equipment_id` lewat `GET /api/v1/equipments/:id`.
- **Service 4 (Rental):** sediakan endpoint internal **`GET /api/v1/internal/inquiries/:id`** *(dengan header `X-Internal-API-Key`)* yang mengembalikan `status`, `agreed_price`, `hospital_id`, dan **array `items`**.
