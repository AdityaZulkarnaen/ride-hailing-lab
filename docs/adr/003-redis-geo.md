# ADR 003 — Redis GEO untuk pencarian kandidat

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../matching.md)

**Status** — Diterima sebagai rancangan Tahap 0. Verifikasi implementasi mengikuti [build plan](../../BUILDPLAN.md).

## Konteks

Lokasi bergerak lebih sering daripada perubahan order. Meminta rute dari semua driver pada setiap order akan memperbesar ukuran tabel ETA.

## Alternatif

Pemindaian semua koordinat mudah dibuat namun bebannya bertambah dengan armada. PostGIS memberi kueri spasial kaya dan menambah kebutuhan pengelolaan ekstensi serta update lokasi di database.

## Keputusan

Simpan lokasi per sesi melalui GEO dan metadata waktu. Cari dengan GEOSEARCH dalam radius, saring umur dan ketersediaan, lalu teruskan kandidat valid ke estimator.

## Konsekuensi

Jumlah pasangan yang dihitung lebih kecil. Driver tercepat di luar radius atau batas kandidat bisa terlewat. ID tanpa metadata harus disaring dan dibersihkan.

## Verifikasi dan kondisi peninjauan

Bandingkan hasil dengan pencarian seluruh armada kecil. Tinjau radius dan jumlah kandidat bila ETA memburuk atau terlalu banyak driver basi mendominasi hasil awal.
