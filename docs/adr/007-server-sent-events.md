# ADR 007 — Server-Sent Events untuk dashboard

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../api-design.md)

**Status** — Diterima sebagai rancangan Tahap 0. Verifikasi implementasi mengikuti [build plan](../../BUILDPLAN.md).

## Konteks

Browser perlu menerima posisi dan perubahan status secara berkala. Perintah pengguna sudah memiliki kontrak HTTP yang dapat dipakai simulator.

## Alternatif

Polling tiap browser mudah namun memperbanyak permintaan kosong. WebSocket mendukung komunikasi dua arah dan memerlukan protokol tambahan untuk kontrol serta penyambungan ulang.

## Keputusan

Gunakan EventSource untuk menerima snapshot awal dan update bernomor. Gunakan HTTP untuk semua perintah. Saat reconnect server mengirim snapshot terkini.

## Konsekuensi

Server perlu membatasi antrean per koneksi dan mengelola klien lambat. Snapshot membuat pemulihan sederhana, tetapi perubahan sementara selama offline dapat terlewat. Riwayat penting disimpan secara terpisah.

## Verifikasi dan kondisi peninjauan

Putuskan koneksi saat order berubah dan saat reset. Tinjau strategi pengiriman jika ukuran snapshot atau frekuensi perubahan membuat browser tertinggal.
