# Tahap 0 · Pemeriksaan dokumentasi

29 Desember 2026 · Windows PowerShell · [Build plan](../../BUILDPLAN.md)

Lingkup tahap ini mencakup empat dokumen utama, dua belas dokumen teknis, tujuh catatan keputusan, format laporan dan catatan pemeriksaan ini. Pemeriksaan awal dilakukan sebelum inisialisasi Git dan penulisan kode aplikasi.

## Lingkungan teramati

| Perintah | Hasil |
|---|---|
| `git --version` | Git 2.47.0.windows.2 |
| `docker compose version` | Docker Compose v5.0.2 |
| `node --version` | v22.20.0 |
| `python --version` | Python 3.13.7 |
| `Get-Command go -ErrorAction SilentlyContinue` | Perintah Go tidak ditemukan di PATH sesi ini |

Ketersediaan CLI Compose belum membuktikan kesiapan daemon. Pada Tahap 1 periksa daemon dan gunakan Go di container bila Go lokal belum tersedia.

## Verifikasi dokumen

Pemeriksaan dijalankan melalui skrip sementara di PowerShell. Python memeriksa isi dan referensi berkas. Node.js memakai markdown-it dan Mermaid yang dipasang di direktori sementara terpisah dari proyek. Percobaan pertama memuat Mermaid saat instalasi masih berjalan dan gagal mengimpor dependency. Setelah instalasi selesai, pemeriksaan penuh berhasil tanpa mengubah diagram.

| Pemeriksaan | Hasil aktual |
|---|---|
| Markdown UTF-8 dan navigasi dari README | 25 berkas berhasil dirender ke HTML dan semua dapat dijangkau |
| Tujuan tautan relatif | 111 tautan lokal valid, termasuk tautan berulang |
| Sintaks diagram | 4 diagram lolos parser Mermaid, mencakup arsitektur, ERD, event dan status |
| Kontrak JSON | 6 contoh lolos parser JSON. ID quote pada permintaan sesuai dengan contoh respons dan TTL 60 detik |
| Kriteria | AC-01 sampai AC-11 ada di PRD, BUILDPLAN dan dokumen pengujian. AGENTS memuat 10 invariant dan direktori ADR berisi 7 keputusan |
| Perubahan status | Lima pasangan transisi di diagram sama dengan tabel |
| Hitung ulang contoh | Subtotal Rp19.000, total Rp28.500, contoh minimum Rp10.000 dan EMA awal 13.750 bps sesuai |

Pemeriksaan sintaks diagram tidak mencakup inspeksi visual di setiap editor. Validasi tautan menghitung tujuan lokal dalam workspace.

## Batas hasil

AC-01 hingga AC-11 masih menunggu implementasi. Tidak ada tes aplikasi, pengujian 100 order, migrasi database, pemrosesan data peta atau benchmark yang dijalankan. Persetujuan berikutnya hanya mencakup Tahap 1 jika diberikan.
