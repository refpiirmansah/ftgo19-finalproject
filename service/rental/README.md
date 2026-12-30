# Service Rental: Kontrak, Tagihan, Pembayaran

```
Inquiry DEAL -> Kontrak DRAFT -> ACTIVE -> COMPLETED / TERMINATED
                    |
                    +-> Tagihan per periode -> Link Midtrans -> PAID
```

## Cara menjalankan

1. Buat database PostgreSQL bernama `rental`. Tabel dibuat otomatis.
2. Salin `.env.example` menjadi `.env`, lalu isi.
3. Jalankan:

```
go mod tidy
go run ./cmd
```

4. Buka terminal kedua untuk membuat token percobaan:

```
go run ./cmd/token
```

5. Buka http://localhost:8084/swagger, atau pakai Insomnia dengan `Authorization: Bearer <token>`.

Pakai Docker: `docker compose up --build`

## Urutan mencoba

| Langkah | Request | Token |
|---|---|---|
| 1. Buat kontrak | `POST /api/v1/contracts` `{"inquiry_id":"3f2b8c1a-5d4e-4a7b-9c2f-1e6a8b9d0c11","start_date":"2026-12-29"}` | Staff |
| 2. Lihat tagihan | `GET /api/v1/contracts/{id}/invoices` | RS |
| 3. Aktifkan | `PATCH /api/v1/contracts/{id}/activate` | Staff |
| 4. Minta link bayar | `POST /api/v1/invoices/{id}/pay-link` | RS |
| 5. Bayar di halaman sandbox | buka `payment_url` | - |
| 6. Cek status | `POST /api/v1/invoices/{id}/check-status` | RS |
| 7. Struk | `GET /api/v1/invoices/{id}/receipt` (setelah lunas) | RS |
| 8. Laporan | `GET /api/v1/reports/transactions?from=2026-12-01&to=2026-12-31` | Admin |

Webhook Midtrans butuh alamat publik (setelah deploy): isi **Payment Notification URL**
di dashboard sandbox dengan `https://<alamat>/api/v1/payments/notification`.
Di laptop, pakai `check-status`.

Menyimpan struk ke file lalu membukanya (PowerShell, ganti `TOKEN`):

```
curl.exe -H "Authorization: Bearer TOKEN" http://localhost:8084/api/v1/invoices/{id}/receipt -o struk.html
start struk.html
```

Semua ID berbentuk UUID. Periode sewa `MONTHLY` (bulanan) atau `YEARLY` (tahunan).
Saat `MOCK_SERVICES=true`, `inquiry_id` berawalan `aaaaaaaa` dianggap sewa tahunan.

## Cara baca kode

Alurnya: `delivery -> usecase -> repository / client`

| File | Isinya | Baca mulai dari |
|---|---|---|
| `internal/domain/domain.go` | bentuk data, status, dan daftar kemampuan (interface) | paling awal |
| `internal/delivery/http.go` | alamat API, token, peran | `Router` |
| `internal/usecase/contract.go` | aturan kontrak | `Create` |
| `internal/usecase/payment.go` | bayar, webhook, laporan | `PayLink` lalu `Notify` |
| `internal/usecase/jobs.go` | tugas berkala | `RunJobs` |
| `internal/repository/postgres.go` | perintah SQL | `StartPayment`, `ApplyStatus` |
| `internal/repository/schema.sql` | tabel (bahan ERD) | - |
| `internal/client/` | memanggil Midtrans dan layanan teman | `midtrans.go` |
| `internal/mock/` | tiruan untuk unit test | `mock.go` |

ERD ada di `docs/ERD.md`, hasil tes di `TESTING.md`.

## Masalah yang sudah diantisipasi

| Kejadian | Penanganan |
|---|---|
| Sudah bayar, status belum berubah | tombol cek status + tugas tiap 5 menit |
| Klik bayar berkali-kali | link lama dipakai lagi |
| Notifikasi palsu | tanda tangan dicek, status diambil ulang dari Midtrans |
| Notifikasi dobel | diabaikan; PAID tidak pernah turun |
| Satu tagihan dibayar dua kali | yang kedua `REFUND_NEEDED`, tidak ikut total lunas |
| Hentikan kontrak saat sedang dibayar | ditunda (409) |
| Riwayat status | tabel `contract_histories`, `invoice_histories`, `transaction_histories`, lengkap dengan pelaku (`actor_id`, `source`) |
| Log webhook | isi notifikasi Midtrans disimpan di `webhook_logs` |
| ID pelacak | setiap request punya header `X-Request-ID` yang juga tertulis di log |
| Link hangus | tagihan bisa dibayar lagi |
| Kontrak dibuat dua kali | `inquiry_id` unik |
| Server mati saat membuat kontrak | setelah 10 menit dibatalkan otomatis, inquiry bisa dipakai lagi |
| Server dimatikan saat ada request | request diselesaikan dulu (maks. 10 detik) |
| Koneksi lambat | ada batas waktu baca dan tulis |
| Perpanjang dobel klik | wajib kirim `current_end_date` |
| Salah klik aktivasi | `undo-activate` (ditolak kalau sudah ada pembayaran) |
| Layanan alat mati saat melepas stok | diulang otomatis |
| RS mengintip data RS lain | 403 |

## Perlu disepakati dengan tim

| Dengan | Yang dibutuhkan |
|---|---|
| Layanan Akun | token HS256 berisi `user_id` (UUID), `role`, `hospital_id` (UUID), `exp`; `JWT_SECRET` sama |
| Layanan Alat | `POST /api/v1/internal/equipments/reserve` dan `/release` dengan `reference_id` (`<id kontrak>:<id alat>`), `equipment_id`, `quantity`, dipanggil sekali per jenis alat. Stok kurang = 409. Release wajib membawa `release_id` (`<reference_id>:release`). Permintaan yang diulang dengan ID sama tidak mengubah stok dua kali; release untuk alat yang tidak pernah dipesan dijawab 404 dan tercatat di log |
| Layanan Tawar | `GET /api/v1/internal/inquiries/:id` berisi `id`, `status` (`DEAL`), `hospital_id`, `agreed_price`, `items[]` (`equipment_id`, `quantity`, `billing_cycle`, `duration`) |
| Layanan Tawar (opsional) | `POST /api/v1/internal/notifications/email` untuk pengingat |

Semua panggilan antar layanan memakai header `X-Internal-API-Key`.
Kalau sudah siap, ubah `MOCK_SERVICES=false`.

Aturan harga: `agreed_price` adalah total seluruh alat selama sewa, dibagi rata per bulan
(sisa pembagian masuk tagihan terakhir). Sewa tahunan juga ditagih tiap bulan. Perpanjangan
memakai cicilan per bulan yang sama. Semua alat dalam satu inquiry harus punya
`billing_cycle` dan `duration` yang sama. Tagihan jatuh tempo di awal bulan sewa, dan saat
kontrak dihentikan hanya tagihan yang belum jatuh tempo yang dibatalkan.

## Aturan tambahan

| Aturan | Keterangan |
|---|---|
| Menunggak | tidak bisa perpanjang |
| Alat telat kembali | `GET /api/v1/reports/late-returns` |
| Uang sudah dikembalikan | `PATCH /api/v1/transactions/:id/refunded` |
| Pengingat | satu tagihan satu kali, untuk jatuh tempo dalam 3 hari |
| Batas bayar | kontrak DRAFT yang belum dibayar lewat 24 jam dibatalkan otomatis, stok kembali. Atur dengan `PAYMENT_DEADLINE_HOURS` (0 = mati) |
| Bayar dulu sebelum aktivasi | nyalakan dengan `REQUIRE_FIRST_PAYMENT=true` |

## Tugas berkala saat deploy

Di Cloud Run server bisa "tidur", jadi tugas berkala dipanggil dari Cloud Scheduler:

```
gcloud scheduler jobs create http rental-jobs --schedule="*/5 * * * *" --uri="https://ALAMAT/api/v1/internal/jobs/run" --http-method=POST --headers="X-Internal-API-Key=ISI_KUNCI"
gcloud scheduler jobs create http rental-reminders --schedule="0 8 * * *" --time-zone="Asia/Jakarta" --uri="https://ALAMAT/api/v1/internal/jobs/reminders" --http-method=POST --headers="X-Internal-API-Key=ISI_KUNCI"
```

## Backup

Pakai backup otomatis Cloud SQL, contoh jam 01.00 WIB:

`gcloud sql instances patch NAMA_INSTANCE --backup-start-time=18:00`

## Belum ada

Denda, refund otomatis lewat API, dan tandai lunas manual.

## Deploy (GCP Cloud Run)

Otomatis: simpan secret `GCP_SA_KEY` dan `GCP_PROJECT_ID` di GitHub, lalu jalankan workflow **deploy**
dari tab Actions. Variabel aplikasi diisi sekali di halaman Cloud Run.
Folder `.github` harus berada di akar repository.

Deploy dengan `Dockerfile`, pakai PostgreSQL yang bisa diakses Cloud Run, isi variabel dari `.env.example`
dengan `MOCK_SERVICES=false`. Cloud Run bisa tertidur, jadi buat dua jadwal di Cloud Scheduler
(header `X-Internal-API-Key`):

- tiap 5 menit: `POST /api/v1/internal/jobs/run`
- sekali sehari: `POST /api/v1/internal/jobs/reminders`
