# ADR 002 — PostgreSQL menentukan status bisnis

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../database.md)

**Status** — Diterima sebagai rancangan Tahap 0. Verifikasi implementasi mengikuti [build plan](../../BUILDPLAN.md).

## Konteks

Hasil GEOSEARCH dapat dibaca dua worker pada waktu hampir bersamaan. Perubahan order, penggunaan quote dan event perlu berhasil atau gagal bersama.

## Alternatif

Lock di memori hanya melindungi satu proses. Reservasi di Redis memerlukan rekonsiliasi ketika penyimpanan order gagal atau lock berakhir.

## Keputusan

Simpan driver, order, quote, pembayaran dan outbox di PostgreSQL. Hitung kapasitas dari penugasan aktif. Gunakan Redis untuk lokasi terkini serta statistik yang memiliki batas waktu.

## Konsekuensi

Keputusan akhir dapat diuji dalam satu transaksi. Ketergantungan pada database meningkat. Setelah Redis pulih, lokasi perlu dikirim ulang sebelum driver dapat dipilih.

## Verifikasi dan kondisi peninjauan

Uji rollback dan hilangnya Redis. Tinjau pola akses jika waktu tunggu lock atau beban database mulai mendominasi latensi. Pertahankan invariant transaksi saat mengubah penyimpanan.
