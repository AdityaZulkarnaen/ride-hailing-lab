# Panduan agen Ride-Hailing Lab

Berlaku untuk seluruh workspace. Tujuan proyek adalah membantu pemilik memahami keputusan backend melalui kode sederhana, eksperimen yang bisa diulang dan dokumentasi berbahasa Indonesia.

## Urutan kerja

1. Baca [PRD](PRD.md), [BUILDPLAN](BUILDPLAN.md), [README](README.md) dan dokumen domain terkait. Cek perubahan lokal. Pertahankan pekerjaan pengguna.
2. Kerjakan satu tahap yang telah disetujui. Jelaskan keputusan dan trade-off sebelum perubahan besar. Buat folder ketika ada isi yang diperlukan.
3. Jalankan tes tahap tersebut dan regresi tahap sebelumnya. Perbaiki akar masalah. Catat perintah, lingkungan, hasil aktual, kegagalan dan tes yang belum berjalan beserta alasannya.
4. Perbarui README dengan cara menjalankan, keputusan, trade-off dan keterbatasan. Sinkronkan kontrak, ADR dan checklist dengan hasil nyata. Simpan laporan menggunakan [format laporan](docs/reports/README.md).
5. Laporkan hasil dan berhenti. Tunggu persetujuan pengguna sebelum masuk tahap berikutnya.

## Git dan GitHub

- Gunakan `main` untuk versi stabil. Untuk pekerjaan berikutnya, buat branch singkat berdasarkan tujuan, misalnya `feat/order-lifecycle` atau `fix/stale-driver-location`.
- Buat satu commit untuk satu perubahan yang bisa ditinjau beserta tes terkait. Gunakan [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/) dengan ringkasan imperatif bahasa Inggris, misalnya `feat(order): enforce valid state transitions`, `test(matching): verify concurrent driver allocation` atau `docs: explain quote expiry`.
- Pilih tipe sesuai perubahan seperti `feat`, `fix`, `test`, `docs`, `refactor`, `chore`, `build` atau `ci`. Tandai perubahan kontrak yang memutus kompatibilitas dengan `!` dan jelaskan migrasinya di badan commit.
- Periksa `git status`, pilih file yang relevan, tinjau `git diff --cached` dan jalankan `git diff --cached --check`. Pastikan tidak ada rahasia, data lokal atau perubahan pengguna yang tidak terkait.
- Push ke `origin` setelah setiap bagian kerja yang utuh lolos pemeriksaan yang relevan dan pada akhir tahap bila masih ada commit lokal. Gunakan upstream branch yang sesuai dan verifikasi hash remote. Hindari push otomatis berbasis waktu dan force push.
- Sebelum menggabungkan ke `main`, tinjau diff dan jalankan regresi tahap terkait. Jika remote telah berubah, ambil perubahan terbaru dan selesaikan perbedaan tanpa menimpa pekerjaan orang lain. Laporkan branch, commit yang terkirim dan kendala sinkronisasi.

## Aturan implementasi

- Gunakan nama kode berbahasa Inggris. Tulis komentar untuk menjelaskan alasan, terutama batas transaksi, retry dan pembulatan.
- Satu Go module, dua entry point. Pisahkan HTTP, aturan bisnis dan akses data di dalam modul domain. Gunakan constructor injection sederhana. Definisikan interface kecil di sisi pemakai saat diperlukan.
- Utamakan standard library, SQL eksplisit dan query berparameter. Teruskan context serta batas waktu ke I/O. Hindari panggilan jaringan lain selama memegang lock PostgreSQL.
- Gunakan konfigurasi tervalidasi untuk semua parameter operasional dan harga. Rahasia hanya dari lingkungan lokal. Jangan simpan kredensial, data OSM besar, atau hasil build di Git.
- Backend mengendalikan simulasi. UI dan simulator memakai kontrak HTTP yang sama untuk aksi bisnis. UI tidak menghitung tarif atau memutuskan status.
- Simpan waktu UTC, jarak meter, durasi detik dan uang rupiah bulat. Ikuti [kontrak API](docs/api-design.md) untuk urutan koordinat.

## Invariant yang harus dijaga

| ID | Pemeriksaan wajib |
|---|---|
| INV-01 | Satu driver maksimal satu order MATCHED atau PICKED_UP melalui partial unique index PostgreSQL |
| INV-02 | REQUESTED → MATCHED → PICKED_UP → COMPLETED. CANCELLED hanya dari REQUESTED atau MATCHED |
| INV-03 | Abaikan lokasi berumur lebih dari 30 detik, termasuk setelah menunggu lock |
| INV-04 | Sejak Tahap 3 satu quote menghasilkan paling banyak satu order, termasuk setelah pembatalan |
| INV-05 | Tolak quote saat waktu server mencapai atau melewati expires_at |
| INV-06 | Salin tarif terkunci dari quote, jangan hitung ulang saat pemesanan |
| INV-07 | Simpan perubahan dan event bisnis lewat outbox dalam satu transaksi sejak Tahap 1 |
| INV-08 | Deduplicasi event dan simpan efek consumer dalam transaksi yang sama |
| INV-09 | Payment memakai Idempotency-Key dan tidak boleh menagih dua kali |
| INV-10 | Gunakan int64 dan BIGINT untuk IDR, dengan aturan pembulatan eksplisit |

## Integritas pengujian

Ikuti [matriks tes](docs/testing.md). Pertahankan tes 100 order bersamaan, 10 driver, tepat 10 MATCHED, 90 REQUESTED, dan nol penugasan ganda. Gunakan PostgreSQL serta Redis sungguhan. Jangan kurangi konkurensi, longgarkan assertion, abaikan error, atau ulangi hanya sampai mendapat satu hasil hijau. Jalankan race detector bila didukung. Bedakan tes gagal, terlewat, terhalang lingkungan dan lulus. Jangan menghapus volume atau data pengguna untuk menyiapkan tes.
