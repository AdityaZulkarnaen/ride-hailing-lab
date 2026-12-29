# Tahap 3 · Harga, quote dan lonjakan demand

29 Desember 2026 · Backend `eacfc7d` · Dashboard `e52a24a` · [Cara menjalankan](../../README.md) · [Kontrak API](../api-design.md) · [Keluaran Go dengan race detector](tahap-3-race.txt)

**AC-07 dan AC-08 lulus.** Satu quote hanya menghasilkan satu order. Tarif asli tetap terkunci selama beban naik. Pengali per area berubah mengikuti antrean nyata dari generator. UI kini berbahasa Inggris, termasuk kontrol, status, bantuan, pesan kesalahan dan label aksesibilitas. Nama pada tile mengikuti data OpenStreetMap.

## Lingkungan

PowerShell di Windows, Docker Desktop Linux amd64 dengan 4 CPU dan sekitar 5,8 GiB RAM, Docker Engine 29.2.1 dan Compose v5.0.2. Go 1.25.14, PostgreSQL 17.12, Redis 7.4.12. Node.js 22.20.0, npm 10.9.3, Next.js 16.5.3 dan Chrome lewat Playwright. OSRM v5.27.1 menggunakan [dataset Jakarta Tahap 2](tahap-2.md). Seluruh order sintetis.

[Konfigurasi harga](../../configs/pricing.yaml) memakai Rp5.000 dasar, Rp2.500/km, Rp250/menit, minimum Rp10.000 dan masa berlaku 60 detik. Grid 1 km, satu sampel tiap 5 detik dengan jendela 60 detik, target rasio 1, gain 0,5, alpha 0,25, batas 2,5×. Satu worker memperbarui Redis. PostgreSQL menyimpan quote, tarif order dan event bisnis. Detail pembulatan dan rumus ada di [dokumen harga](../pricing.md).

## Reproduksi dan hasil akhir

Jalankan dari root repo dengan dataset yang telah disiapkan. Lihat [panduan lokal](../local-development.md) untuk instalasi dependensi. Perintah pemeriksaan akhir di bawah lulus dengan exit code 0. Server Next.js tetap berjalan untuk tes browser.

```powershell
docker compose -p ride-hailing-test up -d --wait postgres redis
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'gofmt -w . && go vet -tags=integration ./... && go test -tags=integration -count=1 -v ./...'
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'go vet -tags=integration ./... && go test -race -tags=integration -count=3 -v ./...'
docker compose -p ride-hailing-test down

docker compose --env-file data/osrm/active.env --profile routing up -d --build
.\scripts\smoke.ps1
Set-Location frontend
npm.cmd run build
npm.cmd run check
npm.cmd run start -- --port 13000
# Di terminal kedua, dari frontend
npm.cmd run test:e2e
```

| Pemeriksaan | Hasil yang diamati |
|---|---|
| Migrasi 003 | Migrasi dari nol dan pengulangan pada schema tes lulus. Pada database demo, 11 order Tahap 2 tetap COMPLETED dengan price_source legacy serta fare_idr dan quote_id kosong. Sesi baru mulai dalam READY. Lima perjalanan baru selesai dengan lima quote berbeda dan tarif Rp16.284 per perjalanan. |
| [Hitungan harga](../../backend/internal/pricing/pricing_test.go) | 4.200 m dan 840 detik menghasilkan subtotal Rp19.000. Pengali 1,5× memberi Rp28.500. Subtotal Rp6.000 pada pengali sama memerlukan penyesuaian Rp1.000 hingga minimum Rp10.000. Pembulatan setengah ke atas dan penolakan overflow lulus. |
| [Seratus quote berbeda](../../backend/tests/integration/concurrency_test.go) | Dua mode matching dan tiga ulangan race. Keenam pengujian menghasilkan 100 order, 10 MATCHED, 10 driver unik, 90 REQUESTED, nol duplikasi dan 110 event. Quote dan tarif setiap respons cocok dengan inputnya. |
| [Satu quote untuk 100 permintaan](../../backend/tests/integration/pricing_test.go) | Tiap ulangan menghasilkan 1 HTTP 201 dan 99 HTTP 409 QUOTE_USED. Semua mengarah ke ID order yang sama. Pembatalan tetap tidak membebaskan quote. |
| Kedaluwarsa dan rollback | Pengujian mengamati permintaan menunggu lock PostgreSQL sebelum expiry. Sesudah lock dilepas, permintaan ditolak QUOTE_EXPIRED. Saat insert outbox dipaksa gagal, pembuatan order ikut batal. Quote yang sama berhasil dipakai setelah kendala dihapus. |
| Surge dan data hilang | 10 order otomatis jatuh dalam sel target. Pengali menjadi 1,375×, sel tetangga 1×. Tarif awal Rp11.733 tetap berlaku saat quote baru bernilai Rp16.133. Penghapusan key statistik sesi tes membuat quote baru dan GET /surge gagal 503. Quote lama tetap bisa dipesan. Sampel segar memulihkan layanan. |
| Regresi Go | Vet dan tes integrasi biasa lulus dalam 10,170 detik untuk paket integrasi. Tiga putaran race lulus dalam 34,468 detik untuk paket yang sama. Tidak ada tes Go yang dilewati. |
| Smoke test OSRM | 16 driver, laju 0, seed 42. Monas ke Bundaran HI sejauh 4.012 m dalam 301 detik. Tarif terkunci Rp16.284. REQUESTED → MATCHED → PICKED_UP → COMPLETED versi 4. |
| [Pemesanan Chrome](../../frontend/e2e/booking.spec.ts) | Build dan TypeScript lulus. Dua tes akhir lulus dalam 10,7 detik pada 1366 × 768 dan 390 × 844. Pemeriksaan meliputi lang=en, atribusi, dua klik, rincian harga, harga di layar, payload hanya quote_id, kecocokan tarif, matching dan reconnect. |

## Percobaan lonjakan terpisah

Gunakan proyek Compose terpisah dengan sesi READY. Tes ini menambah 30 order, sehingga tidak dijalankan di sesi demo utama. Untuk pengulangan pada proyek uji yang sama, arsipkan sesi pengujian lewat Reset simulation dahulu. Pertahankan volume dan riwayat.

```powershell
# Terminal terpisah dari root
$env:API_PORT='18083'
docker compose -p ride-hailing-pricing --env-file data/osrm/active.env --profile routing up -d --build
Set-Location frontend
$env:API_URL='http://127.0.0.1:18083'
npm.cmd run dev -- --webpack --port 13003

# Terminal lain dari frontend
$env:LAB_URL='http://127.0.0.1:13003'
$env:LAB_SPIKE_TEST='1'
npm.cmd run test:e2e -- --grep "Demand spike"
```

**Lulus dalam 1,2 menit, exit 0.** Satu driver, laju dasar nol, seed 42. Browser meminta quote Monas ke Bundaran HI, lalu memicu tambahan 60 order/menit selama 30 detik di sel 16:22. Peta menampilkan pengali. Quote awal Rp16.284 tetap berlaku sampai kedaluwarsa. Tombol berubah menjadi Refresh fare. Sesudah konfirmasi pengguna, quote baru bernilai Rp39.360 dengan pengali 2,4171×. Sistem tidak memesan otomatis.

Untuk mengamati pemulihan, batalkan hanya order REQUESTED buatan tes lewat `POST /orders/{id}/cancel` dengan X-Run-Id. Periksa `GET /surge?lat=-6.1754&lon=106.8272` setiap 10 detik. PostgreSQL mencatat 27 CANCELLED dan 3 COMPLETED dengan 30 quote berbeda.

| Waktu sampel UTC | Pengali |
|---|---:|
| 13:06:00 | 2,4889× |
| 13:06:20 | 2,4965× |
| 13:06:50 | 2,4994× |
| 13:07:00 | 1,9137× |
| 13:07:10 | 1,5140× |
| 13:07:30 | 1,1626× |
| 13:09:05 | 1,0007× |
| 13:09:55 | 1,0000× |

Nilai masih naik sesaat setelah pembatalan karena jendela menyimpan sampel lama. Setelah sampel keluar, EMA menurunkan pengali secara bertahap. Sesi terpisah dan tes unit sama-sama kembali ke 1×. Hentikan Next dev dengan Ctrl+C lalu jalankan `docker compose -p ride-hailing-pricing --env-file data/osrm/active.env --profile routing down` dari root.

## Kegagalan dan batas

- Tes integrasi awal gagal dengan exit 1 dan HTTP 503. Kueri sesi memilih enam kolom saat Scan menunggu tujuh. Penambahan kolom spike pada daftar SELECT dan RETURNING memperbaiki penyebabnya. Tenggat 20 detik dan jumlah pemesan serentak tetap.
- Worker demo mencatat koneksi ditolak saat API belum siap. Tick berikutnya berhasil dan perjalanan selesai tanpa intervensi.
- Tes browser memakai tile SVG sintetis agar tidak membebani server publik. Rute OSRM, SSE, PostgreSQL dan Redis berjalan lokal. Ketersediaan tile internet tidak diuji.
- Satu simulator aktif per sesi dan satu jadwal lonjakan pada satu waktu. Jeda lebih dari dua interval sampel dapat mengosongkan riwayat surge di Redis. Masa berlaku quote tetap mengikuti jam PostgreSQL.
- Setiap quote mengandung geometri perjalanan sehingga kebutuhan penyimpanan meningkat. Worker yang crash setelah order sukses sebelum checkpoint masih dapat meminta quote baru untuk input yang sama. Deduplikasi berbasis quote hanya melindungi penggunaan ulang ID yang sama.

Tahap 4 mencakup Kafka KRaft, publisher outbox, notifikasi dan pembayaran simulasi. Implementasinya menunggu persetujuan.
