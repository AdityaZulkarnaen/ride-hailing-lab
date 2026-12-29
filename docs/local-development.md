# Pengembangan lokal di Windows

[Beranda](../README.md) · [Tahapan](../BUILDPLAN.md)

## Tahap 1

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

Smoke test membuat satu driver dan satu order permanen di database demo. Setiap perjalanan lengkap menambah empat baris outbox. Jalankan pada sesi tanpa permintaan lain yang menunggu. Lokasi driver hanya berlaku 30 detik. Kirim ulang posisi menggunakan waktu UTC sekarang bila ingin memesan lagi secara manual.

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

- `configs/app.yaml` mengatur alamat layanan, timeout, interval SSE, retry publisher dan consumer. Rahasia koneksi berasal dari variabel lingkungan. `.env.example` hanya berisi contoh aman.
- `configs/matching.yaml` mengatur radius, batas kandidat, umur lokasi maksimum 30 detik, interval pencarian, strategi, batas batch dan kecepatan fallback.
- `configs/pricing.yaml` mengatur [seluruh parameter harga](pricing.md). `configs/simulation.yaml` mengatur wilayah, seed, jumlah driver, order per menit, tick dan lonjakan.
- Validasi konfigurasi sebelum proses menerima pekerjaan. Laporkan nama parameter bermasalah tanpa menulis rahasia. Simpan konfigurasi efektif tanpa rahasia bersama hasil eksperimen.
- Gunakan nama proyek Compose, database, namespace Redis, topik dan volume terpisah untuk pengujian. Jangan reset volume pengembangan saat mengulang tes. Simpan PBF dan hasil OSRM di `data/osrm/` di luar Git.

## Checklist dokumentasi per tahap

Tambahkan perintah yang sudah dijalankan untuk persiapan, startup, migrasi, smoke test, tes lengkap dan penghentian aman. Catat URL lokal, status yang diharapkan, cara melihat log dan keterbatasan yang dijumpai. Jangan menampilkan perintah menjalankan aplikasi sebagai siap pakai sebelum file terkait tersedia.
