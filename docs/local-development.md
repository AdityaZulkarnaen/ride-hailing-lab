# Pengembangan lokal di Windows

[Beranda](../README.md) · [Tahapan](../BUILDPLAN.md)

## Tahap 0

Seluruh pekerjaan saat ini berupa Markdown UTF-8. Buka folder di editor dan gunakan pratinjau Markdown dengan dukungan Mermaid. Tidak ada service yang harus dinyalakan. Di PowerShell, perintah berikut memeriksa alat yang tersedia tanpa menjalankan aplikasi.

```powershell
Get-Location
Get-ChildItem -Force
Get-Command git, docker, go, node, npm -ErrorAction SilentlyContinue
git --version
docker compose version
```

CLI Compose dan daemon Docker memiliki pemeriksaan terpisah. Gunakan `docker info` saat akan menjalankan container. Jika gagal, periksa Docker Desktop dan konteks Docker yang dipilih sebelum memulai layanan.

## Rencana lingkungan

| Mulai | Kebutuhan | Cara memeriksa saat implementasi |
|---|---|---|
| 1 | Git, Docker Compose, PostgreSQL, Redis, Go | Catat versi image, jalankan pemeriksaan kesehatan, migrasi database uji dan tes Go |
| 2 | OSRM, Osmium, Node.js dan package manager | Uji rute lokal, build frontend dan periksa browser |
| 4 | Kafka dalam mode KRaft | Pastikan broker menerima event uji dan consumer menyimpan efeknya |
| 5 | Lingkungan eksperimen terpisah | Catat CPU, RAM, batas container dan versi data peta |

Jika Go tidak ada di PATH, sediakan target tes dengan image Go yang sama dengan tahap build. Pertahankan perintah PowerShell langsung di README agar Makefile bersifat opsional. Versi dependency akan dikunci setelah kompatibilitasnya diuji.

## Konfigurasi dan isolasi

- `configs/app.yaml` mengatur alamat layanan, timeout, interval SSE, retry publisher dan consumer. Rahasia koneksi berasal dari variabel lingkungan. `.env.example` hanya berisi contoh aman.
- `configs/matching.yaml` mengatur radius, batas kandidat, umur lokasi maksimum 30 detik, interval pencarian, strategi, batas batch dan kecepatan fallback.
- `configs/pricing.yaml` mengatur [seluruh parameter harga](pricing.md). `configs/simulation.yaml` mengatur wilayah, seed, jumlah driver, order per menit, tick dan lonjakan.
- Validasi konfigurasi sebelum proses menerima pekerjaan. Laporkan nama parameter bermasalah tanpa menulis rahasia. Simpan konfigurasi efektif tanpa rahasia bersama hasil eksperimen.
- Gunakan nama proyek Compose, database, namespace Redis, topik dan volume terpisah untuk pengujian. Jangan reset volume pengembangan saat mengulang tes. Simpan PBF dan hasil OSRM di `data/osrm/` di luar Git.

## Checklist dokumentasi per tahap

Tambahkan perintah yang sudah dijalankan untuk persiapan, startup, migrasi, smoke test, tes lengkap dan penghentian aman. Catat URL lokal, status yang diharapkan, cara melihat log dan keterbatasan yang dijumpai. Jangan menampilkan perintah menjalankan aplikasi sebagai siap pakai sebelum file terkait tersedia.
