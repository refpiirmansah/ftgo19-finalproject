# AlKes Med

> **Platform Infrastruktur Sewa & KSO Alat Kesehatan Terintegrasi**  
> Final Project Hacktiv8 Full Time Golang Bootcamp (`FTGO-019`) — **SDG 9: Industry, Innovation, and Infrastructure**

---

## 1. Latar Belakang & Solusi

Banyak fasilitas kesehatan (RS tipe B/C, klinik, dan puskesmas) membutuhkan alat kesehatan modern (seperti ventilator, USG, X-Ray, atau monitor pasien), tetapi terbebani **biaya pembelian awal (CapEx)** yang sangat tinggi serta proses pengadaan dan negosiasi yang masih manual.

**AlKes Med** hadir sebagai platform B2B milik penyedia/distributor alat kesehatan yang mendigitalisasi:
- **Pencarian & Katalog Alkes** berbasis **Elastic Search** agar faskes cepat menemukan spesifikasi alat yang sesuai.
- **Model Sewa / KSO (Kerja Sama Operasional)** dengan pilihan siklus tagihan fleksibel.
- **Negosiasi Harga 2 Arah (*Counter-Offer*)** yang transparan dan tercatat rapi di sistem.
- **Otomasi Kontrak & Notifikasi** menggunakan **Cron Job** dan **RabbitMQ Worker**.

### Dampak Keberlanjutan (SDG 9)
- Memperkuat infrastruktur layanan kesehatan yang tangguh dan merata hingga RS daerah/kelas menengah.
- Mempercepat inovasi digital pada rantai pasok alat kesehatan (paperless procurement & audit trail negosiasi).
- Mendorong efisiensi aset medis melalui skema sewa/KSO terkelola sehingga mengurangi alat medis yang menganggur atau rusak tanpa perawatan.

---

## 2. Role & Hak Akses (2 Role)

Platform ini menggunakan **2 role utama** dengan **JWT Authentication & RBAC**:

| Role | Siapa | Hak Akses Utama |
| :--- | :--- | :--- |
| **`admin`** | **Vendor / Penyedia Alkes** | Kelola kategori & katalog alat (`equipments`), kelola seluruh pengajuan sewa/KSO, tanggapi negosiasi (`Approve` / `Reject` / `Counter-Offer`), kelola status kontrak & pengiriman, lihat laporan/dashboard & backup data |
| **`user`** | **Faskes (RS Tipe B/C / Klinik)** | Register & kelola profil faskes, cari & filter alat kesehatan, ajukan permintaan sewa/KSO, lakukan tawar-menawar & terima/tolak `Counter-Offer`, lihat riwayat transaksi, invoice, & status kontrak aktif |

---

## 3. Alur Bisnis Utama

```mermaid
flowchart LR
    A["Faskes (user) Register & Login"] --> B["Cari Alkes (Elastic Search)"]
    B --> C["Ajukan Sewa / KSO"]
    C --> D{"Negosiasi Harga?"}
    D -- "Ya" --> E["Counter-Offer 2 Arah"]
    E --> F["Admin (Vendor) Setujui / Tolak"]
    D -- "Tidak" --> F
    F -- "Disetujui" --> G["Kontrak Aktif & Invoice"]
    G --> H["RabbitMQ Worker Kirim Email"]
    G --> I["Cron Job Cek Jatuh Tempo / Expired"]
    I --> J["Perpanjangan / Pengembalian Alat"]
```

---

## 4. Fitur Utama

### Fitur Inti
1. **Autentikasi & Otorisasi** — Register, Login, JWT, dan RBAC (`admin` & `user`).
2. **Manajemen Kategori & Alat Kesehatan** — CRUD katalog, stok/unit, spesifikasi, status ketersediaan, dan `billing_cycle`.
3. **Pencarian Cerdas (Elastic Search)** — Full-text search & filter alat kesehatan berdasarkan kategori, spesifikasi, status, dan rentang harga.
4. **Transaksi Sewa / KSO & Kontrak** — Pembuatan pengajuan, detail item alat, durasi kontrak, dan pelacakan status transaksi.
5. **Negosiasi 2 Arah (*Counter-Offer*)** — Riwayat penawaran harga/durasi antara `user` (faskes) dan `admin` (vendor) hingga sepakat atau ditolak.
6. **Job Scheduling (Cron Job)** — Pengecekan otomatis kontrak yang mendekati jatuh tempo atau melewati masa sewa (`Expired`).
7. **Notifikasi Asinkron (RabbitMQ)** — Mengirim notifikasi email otomatis saat status pengajuan/negosiasi berubah atau kontrak akan habis.
8. **Laporan & Dokumentasi** — Ringkasan laporan transaksi, dokumentasi API (**Swagger**), **Unit Test**, dan kontainerisasi (**Docker Compose**).

### Fitur Tambahan *(Stretch Goal)*
- **Redis Caching** untuk katalog alat kesehatan yang sering diakses.
- **PDF Invoice** atau integrasi **Payment Gateway Sandbox** (Midtrans/Xendit).

---

## 5. Rencana Tech Stack

- **Bahasa & Framework:** Go, Echo v5, *(opsional gRPC untuk komunikasi antar service)*
- **Database Utama:** PostgreSQL
- **Search Engine:** Elastic Search
- **Cache:** Redis *(stretch goal)*
- **Message Broker:** RabbitMQ (notifikasi email worker)
- **Scheduler:** `robfig/cron/v3`
- **Auth & Docs:** JWT, bcrypt, Swagger (`echo-swagger/v2`)
- **Testing & Infra:** Go `testing`, Docker & Docker Compose

---

## 6. Rancangan Awal Entitas (ERD Ringkas)

| Tabel | Peran & Kolom Inti (Draft) |
| :--- | :--- |
| **`users`** | `id`, `name`, `email`, `password`, `role` (`'admin'` / `'user'`), `organization_name`, `created_at` |
| **`categories`** | `id`, `name`, `description` |
| **`equipments`** | `id`, `category_id`, `name`, `description`, `specs`, `base_price`, `billing_cycle`, `stock`, `status` |
| **`transactions`** | `id`, `user_id`, `start_date`, `end_date`, `total_cost`, `status`, `created_at` |
| **`transaction_items`** | `id`, `transaction_id`, `equipment_id`, `quantity`, `agreed_price` |
| **`negotiations`** | `id`, `transaction_id`, `sender_id`, `proposed_cost`, `notes`, `status` (`'pending'` / `'accepted'` / `'rejected'` / `'counter'`), `created_at` |
| **`reports`** / **`backups`** | Ringkasan laporan transaksi & catatan backup *(sesuai kebutuhan akhir tim)* |

> Catatan: skema detail & tipe data final akan dimatangkan bersama tim pada tahap desain ERD (`dbdiagram.io`).

---

## 7. Rencana Pembagian Tugas Tim (4 Orang)

| Anggota | Fokus Modul |
| :--- | :--- |
| **`[Nama Anggota 1]`** | Auth Service (JWT, RBAC `admin`/`user`, profil faskes) & Reporting / Dashboard |
| **`[Nama Anggota 2]`** | Equipment & Category Service, **Elastic Search**, & *(stretch)* Redis Cache |
| **`[Nama Anggota 3]`** | Transaction, Kontrak Sewa/KSO, **Negotiation (Counter-Offer)**, & Cron Job |
| **`[Nama Anggota 4]`** | **RabbitMQ Worker** (notifikasi email), Swagger, Unit Test, & Docker Compose / Deploy |

---

## 8. Status Proyek

- [x] Pemilihan tema (**SDG 9**) & nama proyek (**AlKes Med**)
- [x] Kesepakatan 2 role (`admin` = Vendor, `user` = Faskes)
- [ ] Finalisasi ERD & kontrak API
- [ ] Setup arsitektur repository & `docker-compose.yml`
- [ ] Implementasi fitur inti & integrasi antar service
- [ ] Testing, dokumentasi Swagger, & deployment Demo Day
