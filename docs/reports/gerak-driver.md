# Pergerakan driver saat zoom

30 Desember 2026 WIB · Perbaikan AC-05 setelah Tahap 4 · [Panduan UI](../ui-design.md) · [ADR 007](../adr/007-server-sent-events.md)

## Penyebab dan perubahan

Transisi CSS 700 ms mengubah transform marker yang juga dipakai Leaflet untuk zoom. Animasi selesai lebih cepat daripada pembaruan posisi. Di backend, ticker SSE independen dapat berjalan sebelum cache berakhir. Saat itu server membaca nomor urut lama dan melewatkan pengiriman.

- API menjadwalkan pembacaan berikutnya pada waktu kedaluwarsa snapshot bersama. Format SSE tetap sama.
- Browser menginterpolasi koordinat berdasarkan waktu observasi. Saat zoom, Leaflet mengendalikan marker dan browser menunggu sebelum melanjutkan gerakan. Perubahan ini tidak mengubah matching.
- Gerakan dapat tertinggal sekitar satu sampel dan interpolasi di antara sampel dapat memotong sudut jalan. Saat reduced motion aktif, observasi langsung ditampilkan.

## Lingkungan dan langkah uji

Windows, PowerShell, Docker Desktop Linux 4 CPU dan 5,79 GiB, Go 1.25.14, PostgreSQL 17.12, Redis 7.4.12, Kafka KRaft 3.9.1. Dashboard Next.js 16.5.3, Node 22.20.0 dan Chrome dengan tile SVG lokal. Demo memakai data OSRM Tahap 2, 16 driver, seed 42, laju nol dan interval SSE 1 detik. Berkas sementara dan cache npm memakai drive D karena ruang C terbatas.

```powershell
docker compose -p ride-hailing-test up -d --wait postgres redis kafka
docker compose -p ride-hailing-test run --rm --no-deps tools go test -tags=integration -count=1 -run TestStreamFollowsSnapshotExpiry -v ./tests/integration
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'gofmt -l internal/httpapi/dashboard.go tests/integration/simulation_test.go && go vet -tags=integration,kafka ./... && go test -tags=integration,kafka -race -count=1 -v ./...'
docker compose -p ride-hailing-test down
# Memperbarui API pada demo yang sudah berjalan
docker compose --env-file data/osrm/active.env --profile routing build migrate
docker compose --env-file data/osrm/active.env --profile routing up -d --no-deps api
Set-Location frontend
npm.cmd run build
npm.cmd run check
npm.cmd run start -- --port 13000
# Terminal frontend terpisah
npm.cmd run test:e2e -- --output=test-results/motion-release
```

Untuk menjalankan dari awal, gunakan [petunjuk demo](../../README.md). Percobaan formatter offline sempat gagal dengan ENOTCACHED di cache D. Prettier 3.6.2 dari cache lokal yang sudah ada berhasil memformat kedua file baru.

## Hasil

| Pengujian | Observasi | Status |
|---|---|---|
| TestStreamFollowsSnapshotExpiry sebelum perbaikan | Klien menyambung setelah 60% interval. Snapshot kedua tiba pada 1,606614599 detik sejak snapshot pertama | Gagal, exit 1 |
| Sesudah perbaikan, tes yang sama dalam suite race | Snapshot berturut-turut pada 0, 1,007409162 dan 2,010991649 detik | Lulus, exit 0 |
| gofmt, vet dan regresi Go dengan race detector | 31 tes tingkat atas lulus. Paket integrasi 17,969 detik. Kedua mode 100 order menghasilkan 10 MATCHED, 90 REQUESTED dan nol penugasan ganda | Lulus, exit 0 |
| Build produksi Next.js dan TypeScript | Build selesai dan tsc tidak melaporkan error | Lulus, exit 0 |
| Playwright | 7 tes lulus dalam 59,8 detik. Desktop, seluler, pilihan saat koneksi awal, pembayaran, gerakan satu detik, zoom dan reduced motion | Lulus, exit 0 |

### Pengukuran di browser

[Test Playwright](../../frontend/e2e/motion.spec.ts) menyuntikkan dua driver dengan waktu observasi terkontrol. Mobil bergerak 116,508 piksel untuk perubahan bujur 0,01° pada zoom 14. Saat zoom in dan pembaruan datang bersamaan, mobil tetap sejajar dengan titik acuan hingga zoom selesai, kemudian bergerak 23,302 piksel. Zoom out memperkecil selisih menjadi 12,302 piksel lalu mobil kembali ke acuan. Kasus reduced motion langsung mencapai target pada perubahan pertama.

Sebagai pemeriksaan tambahan, Chrome memuat dashboard produksi dengan data SSE asli. Empat kali zoom bergantian melalui roda mouse mempertahankan 16 ID tampilan tanpa error halaman. Selama 2,5 detik setelah zoom, getBoundingClientRect pada SVG tiap mobil mencatat 359–360 posisi berbeda dari 361 frame. Nilai ini bergantung pada browser dan beban mesin.

Sampel jeda kedatangan data GET /events di localhost, dalam milidetik, dihitung dengan membandingkan waktu penerimaan setiap dua pesan berturut-turut.

```text
Sebelum  1983 1005 1996 1002 2000 1002 1996
Sesudah   996 1004 1007 1003 1004 1004 1004 1004 1003 1005 1005
```

Pengujian memakai tombol zoom serta roda mouse. Gestur pinch pada perangkat fisik belum diuji. Skenario opsional lonjakan demand tidak diulang dalam perbaikan ini. Tahap 5 tetap terpisah.
