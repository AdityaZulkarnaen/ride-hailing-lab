# Ride-Hailing Lab

Simulasi pemesanan mobil di Jakarta untuk mempelajari matching, transaksi dan pergerakan driver. Coba pilih Monumen Nasional dan Bundaran HI. Jarak lurus kedua titik sekitar 2,23 km, sedangkan OSRM menghitung **4,01 km lewat jalan** pada [data uji](docs/reports/tahap-2.md). Perbedaan ini juga menjelaskan mengapa driver terdekat belum tentu tiba lebih dahulu.

**Tahap 2 selesai.** API dan worker Go berjalan dengan PostgreSQL, Redis dan OSRM. Dashboard Next.js menampilkan rute, penumpang dan order aktif lewat SSE. [Tahap 3](BUILDPLAN.md) akan menambahkan tarif, quote dan surge. Kafka serta payment menyusul pada Tahap 4.

## Jalankan demo lokal

Gunakan Docker Desktop dengan container Linux, PowerShell dan Node.js (diuji dengan 22.20). Mulai dari root repo.

```powershell
# Sekali untuk setiap versi data jalan
.\scripts\osrm\prepare.ps1
docker compose --env-file data/osrm/active.env --profile routing up -d --build
Invoke-RestMethod http://127.0.0.1:18080/ready

Set-Location frontend
npm.cmd ci
npm.cmd run build
npm.cmd run start -- --port 13000
```

Untuk mencoba tanpa unduhan peta, cukup jalankan `docker compose up -d --build` sebagai pengganti dua perintah awal. Semua rute ditandai sebagai perkiraan garis lurus. Tile peta tetap membutuhkan internet.

1. Buka [dashboard Jakarta](http://127.0.0.1:13000). Klik **Mulai simulasi** untuk memakai 16 driver, 2 order otomatis per menit dan seed 42. Buka **Kontrol simulasi** sebelum mulai bila ingin mengubahnya. Pilih laju 0 untuk demo manual.
2. Klik peta dua kali atau pilih lokasi cepat. Periksa rute, jarak dan durasi, lalu klik **Pesan perjalanan**. Ikuti driver biru saat menjemput dan ungu saat mengantar.
3. Tutup tab dan buka kembali daftar order aktif. Worker tetap berjalan. Jeda menghentikan simulasi. Reset mengarsipkan sesi beserta riwayatnya dan menyediakan sesi kosong.

## Cara kerja dan kompromi

1. [Simulator](backend/internal/simulator/engine.go) memanggil API yang sama dengan browser. Progres disimpan per tick di PostgreSQL. Ini mudah ditelusuri, tetapi panggilan HTTP berurutan bisa memperlambat satu tick.
2. [Matching](backend/internal/matching/matching.go) mencari driver dalam 3 km lewat Redis GEOSEARCH. OSRM Table mengurutkan maksimal 10 kandidat terdekat per kelompok berdasarkan waktu **driver → jemput**. Batas ini mengurangi biaya dan bisa melewatkan driver lebih cepat di kelompok berikutnya.
3. [Klaim](backend/internal/order/postgres.go) memeriksa umur posisi setelah menunggu lock. [Partial unique index](backend/migrations/001_core.sql) melarang dua order aktif untuk satu driver. Perubahan dan event outbox disimpan bersama. Pembatalan hanya dari REQUESTED atau MATCHED.
4. [SSE](backend/internal/httpapi/dashboard.go) mengirim daftar lengkap tiap pembaruan. Reconnect cukup mengganti isi peta, dengan biaya jaringan yang tumbuh mengikuti jumlah driver dan order. PostgreSQL menyimpan riwayat bisnis.

## Verifikasi

Di terminal kedua dari root repo, jalankan smoke test pada sesi READY atau sesi berjalan dengan driver tersedia. Tes ini membuat order yang tersimpan di database demo. Worker menangani penjemputan dan pengantaran sampai `COMPLETED version=4`.

```powershell
.\scripts\smoke.ps1
docker compose -p ride-hailing-test run --rm tools
docker compose -p ride-hailing-test run --rm tools go test -race -tags=integration -count=3 -v ./...
docker compose -p ride-hailing-test down
Set-Location frontend
npm.cmd run check
npm.cmd run test:e2e
```

Tes Go memakai PostgreSQL dan Redis terpisah. Tes browser memakai Chrome, dashboard aktif dan data Jakarta dengan OSRM. Lihat [panduan lokal](docs/local-development.md) untuk prasyarat, log, port dan cara menghentikan demo. [Regresi Tahap 2](docs/reports/tahap-2.md) menghasilkan tepat 10 MATCHED, 90 REQUESTED dan nol penugasan ganda per 100 order.

## Alur kontribusi

Gunakan branch singkat untuk setiap perubahan dan ikuti [panduan Git proyek](AGENTS.md#git-dan-github). Setiap commit memakai Conventional Commits. Push dilakukan setelah satu bagian kerja selesai dan pemeriksaan terkait lulus. Status implementasi dapat ditelusuri melalui [riwayat commit](https://github.com/AdityaZulkarnaen/ride-hailing-lab/commits/main/) dan laporan setiap tahap.

## Peta dokumentasi

| Ingin memahami | Baca |
|---|---|
| Batas sistem | [Arsitektur dan ADR](docs/architecture.md) · [Skema data](docs/database.md) · [API](docs/api-design.md) |
| Penugasan | [Status](docs/state-machine.md) · [Pencarian dan transaksi](docs/matching.md) · [OSRM Jakarta](docs/routing.md) |
| Harga dan pembayaran | [Surge dan quote](docs/pricing.md) · [Event, notifikasi dan payment](docs/events.md) |
| Demo | [Simulator](docs/simulator.md) · [Desain UI](docs/ui-design.md) |
| Kontribusi dan bukti | [Panduan agen](AGENTS.md) · [Pengujian](docs/testing.md) · [Format laporan](docs/reports/README.md) |

Data jalan dan peta menggunakan [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Peta menampilkan atribusi pada desktop dan ponsel. Ikuti [kebijakan tile OSM](https://operations.osmfoundation.org/policies/tiles/) saat menjalankan demo.
