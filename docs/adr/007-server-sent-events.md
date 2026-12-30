# ADR 007 — Server-Sent Events untuk dashboard

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../api-design.md)

**Status** Diterapkan dan [diuji pada Tahap 2](../reports/tahap-2.md).

## Konteks

Browser perlu menerima posisi dan perubahan status secara berkala. Perintah pengguna sudah memiliki kontrak HTTP yang dapat dipakai simulator.

## Alternatif

Polling tiap browser mudah namun memperbanyak permintaan kosong. WebSocket mendukung komunikasi dua arah dan memerlukan protokol tambahan untuk kontrol serta penyambungan ulang.

## Keputusan

Gunakan EventSource untuk menerima snapshot awal dan update bernomor. Gunakan HTTP untuk semua perintah. Saat reconnect server mengirim snapshot terkini.

## Konsekuensi

API berbagi satu snapshot per interval. Semua koneksi menunggu waktu kedaluwarsa snapshot yang sama. Timer per koneksi sebelumnya bisa bangun terlalu dini, membaca snapshot lama dan melewatkan satu pembaruan. Tiap update memuat daftar lengkap dan punya tenggat tulis. Ini memudahkan pemulihan tanpa menyimpan antrean per browser. Beban jaringan bertambah seiring jumlah driver, order dan klien. Snapshot membuat pemulihan sederhana, tetapi perubahan sementara selama offline dapat terlewat. Riwayat penting disimpan secara terpisah.

## Verifikasi dan kondisi peninjauan

Putuskan koneksi saat order berubah dan saat reset. Tinjau strategi pengiriman jika ukuran snapshot atau frekuensi perubahan membuat browser tertinggal.
