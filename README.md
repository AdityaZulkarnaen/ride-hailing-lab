# Ride-Hailing Lab

Simulasi pemesanan mobil di Jakarta untuk mempelajari transaksi, pencarian geografis, dan pemrosesan event. Pertanyaan pertama yang akan diuji sederhana. Jika 100 penumpang memesan bersamaan dan hanya ada 10 driver, bagaimana sistem memastikan tepat 10 order mendapat driver yang berbeda?

**Tahap 1 · Core order dan matching.** API dan worker Go menggunakan PostgreSQL serta Redis. Pada [pengujian 100 order](docs/reports/tahap-1.md), 10 driver berbeda mendapat tepat satu order dan 90 order tetap menunggu. UI, OSRM, pricing, quote, Kafka dan payment masih masuk [rencana pengembangan](BUILDPLAN.md).

## Cara menjalankan

Gunakan Docker Desktop dengan container Linux dan Docker Compose. Jalankan dari root proyek di PowerShell. Go di host bersifat opsional.

```powershell
docker compose up -d --build
Invoke-RestMethod http://127.0.0.1:18080/ready
.\scripts\smoke.ps1
```

Smoke test membuat driver dan order sintetis, menunggu worker melakukan matching, lalu memanggil pickup serta complete. Hasil akhirnya `COMPLETED version=4`. Driver demo dinonaktifkan dan riwayat perjalanan tetap tersimpan. Jalankan pada demo tanpa order lain yang menunggu. Gunakan [panduan lokal](docs/local-development.md) untuk port alternatif, log dan pemeriksaan database.

### Menjalankan tes

```powershell
docker compose -p ride-hailing-test run --rm tools
docker compose -p ride-hailing-test run --rm tools go test -race -tags=integration -count=2 -v ./...
docker compose -p ride-hailing-test down
```

Tes memakai PostgreSQL dan Redis nyata dalam proyek Compose terpisah. Hentikan demo dengan `docker compose down`. Volume PostgreSQL tetap tersimpan.

## Cara kerja Tahap 1

1. [API](backend/internal/httpapi/api.go) menerima koordinat Jakarta dan membuat order REQUESTED beserta event di PostgreSQL. Mulai Tahap 3 kontrak ini diganti dengan quote_id.
2. [Worker](backend/internal/matching/matching.go) melakukan polling, memanggil Redis GEOSEARCH dan mengurutkan kandidat berdasarkan ETA garis lurus. Polling mudah diamati, tetapi menambah jeda dan beban baca. ETA ditandai sebagai perkiraan.
3. [Transaksi klaim](backend/internal/order/postgres.go) mengunci order lalu driver dan memeriksa umur posisi setelah menunggu lock. Jika kandidat sudah diambil, worker mencoba kandidat lain. [Partial unique index](backend/migrations/001_core.sql) menjaga keunikan lintas proses.
4. Order dan event disimpan dalam satu transaksi. Event tetap di outbox sampai publisher Kafka tersedia pada Tahap 4. Pembatalan hanya sah dari REQUESTED atau MATCHED.

Baca [PRD](PRD.md), [alur status](docs/state-machine.md), dan [strategi tes](docs/testing.md) untuk memahami keputusan dan bukti pengujiannya.

## Alur demo yang dituju

1. Atur jumlah driver, order per menit, dan seed. Mulai simulasi di peta Jakarta.
2. Klik titik jemput dan tujuan. Tinjau rute, jarak, durasi, rincian tarif dan sisa waktu penawaran.
3. Pesan dengan satu quote. Ikuti driver menjemput dan mengantar penumpang.
4. Picu lonjakan permintaan di satu sel. Amati perubahan pengali dan bandingkan tarif baru dengan quote yang masih terkunci.
5. Ulangi skenario untuk membandingkan dua algoritma matching.

## Keputusan dan konsekuensi arsitektur target

| Pilihan | Manfaat | Biaya yang perlu diamati |
|---|---|---|
| Go, satu modul, proses API dan worker | Aturan domain dapat dipakai kedua proses | Perubahan skema perlu kompatibel dengan keduanya |
| PostgreSQL dan Redis GEO | Transaksi menjaga penugasan, pencarian lokasi cepat | Hasil pencarian perlu diperiksa lagi sebelum penugasan |
| OSRM lokal dan estimasi garis lurus | Simulasi bisa berlanjut saat routing gagal | Estimasi dapat meremehkan waktu jemput |
| Outbox dan Kafka KRaft | Event bisnis mengikuti transaksi | Pengiriman bisa berulang dan harus ditangani consumer |
| Next.js, TypeScript, Tailwind, Leaflet dan SSE | Server mengirim perubahan peta ke browser | Koneksi putus memerlukan sinkronisasi ulang |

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

Data dan peta yang direncanakan menggunakan [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright). Atribusi juga harus selalu terlihat di peta. Ikuti [kebijakan tile OSM](https://operations.osmfoundation.org/policies/tiles/) saat menjalankan demo.
