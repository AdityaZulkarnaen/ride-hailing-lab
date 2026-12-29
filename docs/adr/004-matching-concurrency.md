# ADR 004 — Klaim driver dalam transaksi singkat

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../matching.md)

**Status** — Diterima sebagai rancangan Tahap 0. Verifikasi implementasi mengikuti [build plan](../../BUILDPLAN.md).

## Konteks

Dua order bisa memilih pemenang yang sama. Satu order juga bisa dibatalkan saat perhitungan ETA berlangsung.

## Alternatif

Mutex global membatasi konkurensi dan hanya melindungi satu proses. Menahan lock selama panggilan OSRM memperpanjang antrean ketika jaringan lambat.

## Keputusan

Hitung ETA di luar transaksi. Kunci order lalu driver, periksa ulang status dan umur lokasi. Pakai partial unique index pada driver untuk MATCHED dan PICKED_UP. Tulis event bersama order. Jika kalah, coba kandidat berikutnya.

## Konsekuensi

Keunikan terjaga walau proses lain ikut menulis. Ada biaya retry saat banyak pemesan berkumpul di lokasi sama. Kandidat yang sudah diperingkat bisa berpindah sebelum commit.

## Verifikasi dan kondisi peninjauan

Wajib uji 100 order, 10 driver, tepat 10 MATCHED dan 90 REQUESTED. Ukur konflik, retry dan waktu tunggu sebelum membandingkan strategi batch.
