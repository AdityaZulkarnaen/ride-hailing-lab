# Pengembangan lokal di Windows

[Beranda](../README.md) · [Tahapan](../BUILDPLAN.md)

## Tahap 3

Jalankan perintah dari root repo di PowerShell. Docker Desktop harus menjalankan container Linux. Go dan PostgreSQL lokal tidak diperlukan.

```powershell
Get-Location
Get-ChildItem -Force
Get-Command git, docker, go, node, npm -ErrorAction SilentlyContinue
git --version
docker compose version
```

Periksa daemon dengan `docker info`. Bila belum aktif, buka Docker Desktop dan tunggu sampai siap. Pastikan port host 18080 tersedia. Untuk mengganti port, salin `.env.example` menjadi `.env` jika belum ada, ubah API_PORT dan sesuaikan URL. Gunakan koneksi lokal saja karena autentikasi belum tersedia.

### Demo dengan proses terpisah

Ikuti [README](../README.md) untuk menjalankan OSRM dan dashboard. Perintah di bawah memakai mode garis lurus tanpa dataset. Bila memakai `--env-file data/osrm/active.env` bersama pengaturan lokal, tambahkan `--env-file .env` sebelum berkas dataset. Pastikan password cocok dengan volume PostgreSQL yang sudah ada.

```powershell
docker compose --profile tools config -q
docker compose up -d --build
docker compose ps -a
Invoke-RestMethod http://127.0.0.1:18080/ready
.\scripts\smoke.ps1
docker compose logs --tail 20 api worker migrate
docker compose exec -T postgres psql -U ride -d ride -c "SELECT event_type, count(*) FROM outbox GROUP BY event_type ORDER BY event_type;"
```

Compose menjalankan migrasi dahulu. Status `Exited (0)` untuk migrate menunjukkan sukses. API dan worker memakai image yang sama dengan perintah berbeda. Endpoint /health memeriksa proses API. Endpoint /ready memeriksa koneksi database dan Redis. Jika port diganti ke 18081, jalankan `.\scripts\smoke.ps1 -BaseUrl http://127.0.0.1:18081`.

Smoke test memulai sesi READY dengan 16 driver, laju nol dan seed 42 atau memakai sesi RUNNING yang ada. Jalankan saat ada driver tersedia di dekat Monas. Setiap perjalanan lengkap menambah empat baris outbox. Worker mengirim posisi dan perubahan status secara otomatis.

### Dashboard

Pakai Node.js 22.20 dan npm dari folder `frontend`. Jalankan `npm.cmd ci` setelah clone. Untuk pengembangan, jalankan `npm.cmd run dev -- --webpack --port 13000`. Untuk produksi lokal, jalankan `npm.cmd run build`, `npm.cmd run check` dan `npm.cmd run start -- --port 13000`. Jika port API berubah, atur misalnya `$env:API_URL='http://127.0.0.1:18081'` sebelum build atau dev. Next.js meneruskan `/api/*` ke Go termasuk SSE.

Dengan dashboard dan sesi RUNNING, jalankan `npm.cmd run test:e2e` di terminal lain dari frontend. Gunakan Chrome lokal, 16 driver, laju 0 dan seed 42. Tes menulis dua order demo. Tes memeriksa jarak 4,01 km untuk dataset [laporan](reports/tahap-2.md). Jika memakai data lain, verifikasi perbedaan melalui Route sebelum mengubah ekspektasi. Tile diganti dengan SVG lokal. Opsi `LAB_URL` dan `PLAYWRIGHT_CHANNEL` mengubah URL serta browser.

Hentikan server Next dengan Ctrl+C. Untuk demo OSRM gunakan `docker compose --env-file data/osrm/active.env --profile routing down` dari root repo. Volume tetap tersimpan.

### Pengujian terisolasi

```powershell
docker compose -p ride-hailing-test run --rm tools
docker compose -p ride-hailing-test run --rm tools go vet -tags=integration ./...
docker compose -p ride-hailing-test run --rm tools go test -race -tags=integration -count=2 -v ./...
docker compose -p ride-hailing-test down
```

Profil tools memakai Go pada Linux dengan compiler C untuk race detector. Tanpa argumen, tools menjalankan seluruh tes dengan tag integration dan cache hasil tes dinonaktifkan. Untuk mengisolasi kasus utama, tambahkan `go test -tags=integration -run TestHundredOrders -count=1 -v ./tests/integration` sesudah tools. Setiap tes membuat schema PostgreSQL acak dan namespace Redis berbasis run_id. Pembersihan hanya menyentuh schema serta key milik tes. Volume cache modul dan build dapat dipakai ulang.

Hentikan demo dengan `docker compose down` tanpa opsi penghapusan volume. Data order tetap di PostgreSQL. Setelah mengubah YAML, restart API dan worker. Jika mengubah kode, ulangi build.

## Rencana lingkungan

| Mulai | Kebutuhan | Cara memeriksa saat implementasi |
|---|---|---|
| 1 | Git, Docker Compose, PostgreSQL, Redis, Go | Catat versi image, jalankan pemeriksaan kesehatan, migrasi database uji dan tes Go |
| 2 | OSRM, Osmium, Node.js dan package manager | Uji rute lokal, build frontend dan periksa browser |
| 4 | Kafka dalam mode KRaft | Pastikan broker menerima event uji dan consumer menyimpan efeknya |
| 5 | Lingkungan eksperimen terpisah | Catat CPU, RAM, batas container dan versi data peta |

Versi modul Go terkunci di go.mod dan go.sum. Tag image mengikuti versi minor. Lihat [laporan Tahap 1](reports/tahap-1.md) untuk versi aktual saat pengujian.

## Konfigurasi dan isolasi

- `configs/app.yaml` mengatur alamat layanan, batas area, timeout dan koneksi. Rahasia berasal dari lingkungan.
- `configs/matching.yaml` mengatur radius, batas kandidat, umur posisi 30 detik, polling dan kecepatan fallback.
- `configs/simulation.yaml` mengatur pusat sebaran, tick, kecepatan simulasi, interval SSE dan batas input. Seed, jumlah driver dan laju dipilih saat start. `configs/pricing.yaml` mengatur tarif, TTL quote, ukuran sel, interval sampel dan batas lonjakan. Lihat [uji lonjakan di sesi terpisah](reports/tahap-3.md).
- Validasi konfigurasi sebelum proses menerima pekerjaan. Laporkan nama parameter bermasalah tanpa menulis rahasia. Simpan konfigurasi efektif tanpa rahasia bersama hasil eksperimen.
- Gunakan nama proyek Compose, database, namespace Redis, topik dan volume terpisah untuk pengujian. Jangan reset volume pengembangan saat mengulang tes. Simpan PBF dan hasil OSRM di `data/osrm/` di luar Git.

## Checklist dokumentasi per tahap

Tambahkan perintah yang sudah dijalankan untuk persiapan, startup, migrasi, smoke test, tes lengkap dan penghentian aman. Catat URL lokal, status yang diharapkan, cara melihat log dan keterbatasan yang dijumpai. Jangan menampilkan perintah menjalankan aplikasi sebagai siap pakai sebelum file terkait tersedia.
