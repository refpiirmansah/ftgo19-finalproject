# Rancangan Arsitektur Microservice: Aplikasi Vendor Penyewaan Alat Rumah Sakit

Pembagian yang paling seimbang untuk tim berisi 4 orang pada aplikasi penyewaan alat rumah sakit adalah membagi sistem berdasarkan **domain bisnis (bounded context)**: Identitas & Akses, Katalog Alat, Inquiry & Negosiasi (SMTP), serta Kontrak & Tagihan. Dengan pola ini, setiap anggota memiliki porsi pengerjaan yang setara (CRUD, logika bisnis, integrasi, *unit testing*, dan dokumentasi Swagger).

---

## 1. Pembagian 4 Microservice & Daftar API

Untuk hak akses, sistem menggunakan 3 role utama:
* **`HOSPITAL`**: Pihak rumah sakit / penyewa.
* **`VENDOR_STAFF`**: Tim sales / operasional vendor.
* **`VENDOR_ADMIN`**: Admin utama vendor.
* Ditambah akses **`PUBLIC`** (tanpa login) dan **`INTERNAL`** (khusus komunikasi antar-service).

### Service 1: Auth & User Service (Orang 1)
Fokus pada manajemen akun, verifikasi legalitas rumah sakit (karena sifatnya B2B alat medis), autentikasi JWT, dan manajemen role.

| Method | Endpoint | Fungsi | Hak Akses |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/auth/register` | Registrasi akun pihak rumah sakit | `PUBLIC` |
| `POST` | `/api/v1/auth/login` | Login dan generate JWT (`access_token` & `refresh_token`) | `PUBLIC` |
| `POST` | `/api/v1/auth/refresh` | Memperbarui *access token* yang kedaluwarsa | `Authenticated` |
| `GET` | `/api/v1/users/me` | Melihat profil user / profil RS sendiri | `Authenticated` |
| `PUT` | `/api/v1/users/me` | Memperbarui data profil atau alamat RS | `Authenticated` |
| `POST` | `/api/v1/admin/staff` | Menambahkan akun `VENDOR_STAFF` baru | `VENDOR_ADMIN` |
| `GET` | `/api/v1/hospitals` | Melihat daftar semua RS terdaftar | `VENDOR_ADMIN`, `VENDOR_STAFF` |
| `PATCH` | `/api/v1/hospitals/:id/verify` | Memverifikasi atau *suspend* akun RS sebelum bisa menyewa | `VENDOR_ADMIN` |

### Service 2: Equipment & Inventory Service (Orang 2)
Fokus pada katalog alat kesehatan, spesifikasi teknis, harga dasar sewa (bulanan/tahunan), serta manajemen ketersediaan stok unit.

| Method | Endpoint | Fungsi | Hak Akses |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/v1/categories` | Daftar kategori alat medis (ICU, Radiologi, dll.) | `PUBLIC` |
| `POST` | `/api/v1/categories` | Menambah kategori alat baru | `VENDOR_ADMIN` |
| `GET` | `/api/v1/equipments` | Katalog alat (dukung *search*, filter kategori & ketersediaan) | `PUBLIC` |
| `GET` | `/api/v1/equipments/:id` | Detail spesifikasi alat & harga sewa per bulan/tahun | `PUBLIC` |
| `POST` | `/api/v1/equipments` | Menambah master data alat baru | `VENDOR_ADMIN` |
| `PUT` | `/api/v1/equipments/:id` | Mengubah spesifikasi atau harga dasar alat | `VENDOR_ADMIN` |
| `DELETE` | `/api/v1/equipments/:id` | Menghapus/mengarsipkan alat dari katalog | `VENDOR_ADMIN` |
| `PATCH` | `/api/v1/equipments/:id/stock` | Update jumlah stok fisik atau status *maintenance* | `VENDOR_ADMIN`, `VENDOR_STAFF` |
| `POST` | `/api/v1/internal/equipments/reserve` | Mengunci/mengurangi stok tersedia saat kontrak dibuat | `INTERNAL` |
| `POST` | `/api/v1/internal/equipments/release` | Mengembalikan stok saat masa sewa berakhir | `INTERNAL` |

### Service 3: Inquiry & Negotiation Service + SMTP (Orang 3)
Fokus pada alur pengajuan sewa dari RS, proses tawar-menawar harga, serta integrasi *3rd-party* Email SMTP.

| Method | Endpoint | Fungsi | Hak Akses |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/inquiries` | RS membuat request sewa alat (otomatis kirim email SMTP ke vendor & konfirmasi ke RS) | `HOSPITAL` (Terverifikasi) |
| `GET` | `/api/v1/inquiries` | List inquiry (RS hanya melihat miliknya; Vendor melihat semua) | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `GET` | `/api/v1/inquiries/:id` | Detail inquiry beserta riwayat tawar-menawar | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `POST` | `/api/v1/inquiries/:id/offers` | Mengirim penawaran harga / *counter-offer* + kirim notifikasi via email SMTP | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `PATCH` | `/api/v1/inquiries/:id/accept` | Menyetujui harga akhir (`DEAL`) + kirim email konfirmasi kesepakatan | `HOSPITAL` (own), `VENDOR_ADMIN` |
| `PATCH` | `/api/v1/inquiries/:id/reject` | Menolak atau membatalkan inquiry | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `GET` | `/api/v1/inquiries/:id/email-logs` | Melihat log status pengiriman email SMTP | `VENDOR_STAFF`, `VENDOR_ADMIN` |

### Service 4: Rental Contract & Billing Service (Orang 4)
Fokus pada transaksi setelah kesepakatan tercapai: pembuatan kontrak sewa jangka bulanan/tahunan, perpanjangan, pengembalian alat, dan pencatatan tagihan (*invoice*).

| Method | Endpoint | Fungsi | Hak Akses |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/v1/contracts` | Membuat kontrak sewa dari inquiry `DEAL` & panggil Equipment Service untuk *reserve* stok | `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `GET` | `/api/v1/contracts` | List kontrak sewa | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `GET` | `/api/v1/contracts/:id` | Detail kontrak, periode sewa (bulan/tahun), dan status alat | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `PATCH` | `/api/v1/contracts/:id/activate` | Mengaktifkan kontrak saat alat mulai dikirim/digunakan RS | `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `POST` | `/api/v1/contracts/:id/renew` | Mengajukan/memproses perpanjangan masa sewa | `HOSPITAL` (own), `VENDOR_ADMIN` |
| `PATCH` | `/api/v1/contracts/:id/complete` | Menyelesaikan kontrak (pengembalian alat) & panggil Equipment Service untuk *release* stok | `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `GET` | `/api/v1/contracts/:id/invoices` | Melihat jadwal tagihan bulanan/tahunan untuk kontrak terkait | `HOSPITAL` (own), `VENDOR_STAFF`, `VENDOR_ADMIN` |
| `PATCH` | `/api/v1/invoices/:id/pay` | Memverifikasi dan mengubah status tagihan menjadi `PAID` | `VENDOR_ADMIN` |

---

## 2. Arsitektur Autentikasi & Autorisasi

Agar aman namun tidak membuat sistem lambat, terapkan pola **Stateless JWT Authentication** dengan **RBAC (Role-Based Access Control)** dan **Ownership Check**:

* **Payload JWT (Claims):** Saat user login di Auth Service, token JWT yang dibuat harus menyertakan:
  * `user_id`
  * `role`
  * `hospital_id` (kosong jika staff/admin vendor)
  * `is_verified` (status verifikasi RS)
* **Validasi di Setiap Service:** Keempat service cukup menggunakan middleware JWT yang sama (dengan *shared secret* HS256 atau *public key* RS256 dari Auth Service). Dengan cara ini, Equipment, Inquiry, dan Rental Service tidak perlu menembak Auth Service di setiap *request*.
* **Pencegahan Kebocoran Data (Anti-IDOR):** Pada endpoint bertanda **(own)** seperti `GET /api/v1/inquiries/:id` atau `GET /api/v1/contracts/:id`, middleware dan handler wajib mengecek kecocokan `hospital_id` dari token JWT dengan `hospital_id` milik data di database. Jika berbeda dan rolenya bukan vendor, langsung kembalikan `403 Forbidden`.
* **Keamanan Komunikasi Internal:** Endpoint `/api/v1/internal/...` (seperti *reserve* dan *release* stok) tidak boleh diakses dari luar menggunakan token user biasa. Lindungi dengan header khusus (misalnya `X-Internal-API-Key` yang disimpan di *environment variable*) atau batasi aksesnya hanya di jaringan internal Docker/VPC GCP.

---

## 3. Alur Integrasi Antar-Service

Alur komunikasi secara berurutan berjalan seperti ini:
1. RS mendaftar di **Auth Service**, lalu diverifikasi oleh `VENDOR_ADMIN`.
2. RS melihat katalog di **Equipment Service**, lalu mengajukan permintaan sewa ke **Inquiry Service**.
3. **Inquiry Service** memvalidasi data alat ke **Equipment Service**, menyimpan data, lalu mengirim email via SMTP ke vendor dan RS. Negosiasi berjalan hingga status menjadi `DEAL`.
4. Vendor membuat kontrak di **Rental Contract Service** berdasarkan ID inquiry yang sudah `DEAL`. **Rental Service** memanggil endpoint internal **Equipment Service** untuk mengunci stok dan men-generate jadwal tagihan bulanan/tahunan.
5. Saat masa sewa habis dan alat dikembalikan, **Rental Service** memanggil endpoint internal **Equipment Service** untuk melepaskan stok kembali.

---

## 4. Tips Teknis Sesuai Requirement Proyek

* **Pilihan Tech Stack:** Karena requirement meminta memilih **satu** framework dan **satu** database, kombinasi **Gin (atau Echo) + PostgreSQL** adalah pilihan paling ideal untuk arsitektur REST API dengan dokumentasi Swagger/OpenAPI. Komunikasi antar-service bisa menggunakan HTTP Client bawaan Golang agar tidak menyalahi aturan pemilihan satu framework.
* **Database-per-Service yang Hemat:** Cukup gunakan 1 instance PostgreSQL (baik di Docker maupun Cloud SQL GCP), tetapi buat 4 database/schema terpisah (`db_auth`, `db_equipment`, `db_inquiry`, `db_rental`) dan pastikan tiap service hanya terhubung ke databasenya sendiri.
* **Unit Testing dengan Mocking:** Pisahkan logika ke dalam layer `Handler -> Service -> Repository` menggunakan Go `interface`. Orang 3 wajib membungkus pengiriman SMTP dalam interface agar saat *unit test* tidak benar-benar mengirim email sungguhan, dan Orang 4 membungkus HTTP client ke Equipment Service dalam interface agar bisa di-*mock*.
* **Deployment Docker & GCP:** Buat 1 `Dockerfile` per service dan 1 `docker-compose.yml` di root (plus Nginx sebagai *reverse proxy* sederhana agar semua endpoint bisa diakses lewat satu domain/port). Untuk GCP, masing-masing service sangat cocok di-deploy ke **Google Cloud Run** melalui pipeline CI/CD GitHub Actions.