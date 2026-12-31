# Dokumentasi Pengujian

## Unit test (mocking)

Jalankan: `go test -cover ./...`

| Bagian | Tiruan yang dipakai | Cakupan | Yang dites |
|---|---|---|---|
| delivery | database dan layanan tiruan | 99,4% | semua endpoint: berhasil, peran salah, data salah, kode error |
| usecase | `internal/mock` | 89,5% | semua aturan kontrak, bayar, webhook, tugas berkala |
| client | server HTTP tiruan | 94,0% | Midtrans dan layanan teman, termasuk saat error |
| repository | `go-sqlmock` | 81,9% | query, kunci data, perubahan status |

Cakupan diukur dengan versi library dari Ubuntu, bisa sedikit berbeda di laptop lain.

## Uji alur API (30 Desember 2026)

Lingkungan: PostgreSQL 16, Midtrans **tiruan**, layanan teman **mock**.
59 pemeriksaan lolos (`scripts/smoke_test.py`):

| Kelompok | Skenario |
|---|---|
| Akses | tanpa token 401, peran salah 403, data tidak ada 404 |
| Kontrak | banyak alat, total dibagi per bulan, buat, ganda 409, aktifkan, undo, batal, selesai, terminate, perpanjang, perpanjang dobel 409 |
| Pembayaran | 5 klik bersamaan = 1 transaksi, webhook asli, palsu, dobel, cek status, link hangus |
| Audit | bayar dua kali jadi REFUND_NEEDED, riwayat status tercatat |
| Tugas berkala | tagihan telat, pengingat H-3, kontrak setengah jadi dibereskan |
| Laporan | total lunas benar, hanya admin |
| UUID dan tahunan | ID bukan UUID 400, kontrak tahunan, perpanjang 1 tahun |

Cara mengulang (database harus kosong, `psql` harus terpasang):

1. Di `.env` isi `MOCK_SERVICES=true` serta `MIDTRANS_SNAP_URL` dan `MIDTRANS_API_URL` dengan `http://127.0.0.1:9999`
2. Terminal 1: `python3 scripts/fake_midtrans.py`
3. Terminal 2: `go run ./cmd`
4. Terminal 3: `python3 scripts/smoke_test.py`

Setelah selesai, hapus kedua baris URL itu supaya kembali ke Sandbox asli.

## Belum diuji

Midtrans Sandbox asli, layanan teman yang asli, Docker build, CI/CD di GitHub, dan deploy.
