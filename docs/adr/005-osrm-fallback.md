# ADR 005 — OSRM lokal dengan fallback yang terlihat

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../routing.md)

**Status** Diterapkan dan [diuji pada Tahap 2](../reports/tahap-2.md).

## Konteks

Pengguna memerlukan rute jalan dan estimasi jemput yang masuk akal. Demo juga perlu menjelaskan dampak saat OSRM tidak dapat dihubungi.

## Alternatif

Garis lurus saja mudah direproduksi tetapi mengabaikan jaringan jalan. Menolak seluruh pemesanan saat routing bermasalah menghentikan simulasi.

## Keputusan

Gunakan OSRM Table untuk penjemputan dan Route untuk geometri. Letakkan kedua metode di TravelTimeEstimator. Sediakan implementasi garis lurus dengan is_estimate dan alasan saat terjadi fallback. Tanpa dataset, Compose langsung memilih garis lurus sehingga startup armada tidak menunggu timeout OSRM per driver.

## Konsekuensi

Pengguna dapat melanjutkan demo. Hasil fallback berpotensi terlalu optimistis, termasuk untuk tarif. Pisahkan hasil berdasarkan metode pada laporan dan jangan ubah harga yang sudah dikunci.

## Verifikasi dan kondisi peninjauan

Uji jalan satu arah, hasil parsial dan timeout. Tinjau penggunaan fallback untuk titik tanpa akses jalan jika simulasi dipakai untuk mengukur keterjangkauan nyata.
