# Ride-Hailing Lab

Simulasi pemesanan mobil di Jakarta untuk mempelajari transaksi, pencarian geografis, dan pemrosesan event. Pertanyaan pertama yang akan diuji sederhana. Jika 100 penumpang memesan bersamaan dan hanya ada 10 driver, bagaimana sistem memastikan tepat 10 order mendapat driver yang berbeda?

**Tahap 0 · Dokumentasi desain.** Belum ada aplikasi, migrasi, atau hasil benchmark. Semua fitur di bawah merupakan rancangan. Baca [PRD](PRD.md) untuk memahami produk, lalu ikuti [BUILDPLAN](BUILDPLAN.md) untuk melihat urutan implementasi dan syarat kelulusannya.

## Cara menjalankan

Saat ini buka Markdown di editor yang mendukung Mermaid. Mulai dari [alur order](docs/state-machine.md), [matching](docs/matching.md), lalu [uji 100 order](docs/testing.md). [Panduan lokal](docs/local-development.md) memuat cara memeriksa kesiapan Windows dan Docker. Perintah menjalankan layanan dan tes akan ditambahkan setelah diuji pada setiap tahap.

## Alur demo yang dituju

1. Atur jumlah driver, order per menit, dan seed. Mulai simulasi di peta Jakarta.
2. Klik titik jemput dan tujuan. Tinjau rute, jarak, durasi, rincian tarif dan sisa waktu penawaran.
3. Pesan dengan satu quote. Ikuti driver menjemput dan mengantar penumpang.
4. Picu lonjakan permintaan di satu sel. Amati perubahan pengali dan bandingkan tarif baru dengan quote yang masih terkunci.
5. Ulangi skenario untuk membandingkan dua algoritma matching.

## Keputusan dan konsekuensi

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
