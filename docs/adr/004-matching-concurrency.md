# ADR 004 — Klaim driver dalam transaksi singkat

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../matching.md)

**Status** — Diterapkan pada Tahap 1 dan diuji kembali untuk [dua strategi pada Tahap 5](../reports/tahap-5.md).

## Konteks

Dua order bisa memilih pemenang yang sama. Satu order juga bisa dibatalkan saat perhitungan ETA berlangsung.

## Alternatif

Mutex global membatasi konkurensi dan hanya melindungi satu proses. Menahan lock selama panggilan OSRM memperpanjang antrean ketika jaringan lambat.

## Keputusan

Hitung ETA di luar transaksi. Kunci order lalu driver, periksa ulang status dan umur lokasi. Pakai partial unique index pada driver untuk MATCHED dan PICKED_UP. Tulis event bersama order. Jika kalah, coba kandidat berikutnya. Greedy dan batched berbeda pada urutan pemeriksaan pasangan. Keduanya memakai operasi klaim PostgreSQL yang sama.

## Konsekuensi

Keunikan terjaga walau proses lain ikut menulis. Ada biaya retry saat banyak pemesan berkumpul di lokasi sama. Kandidat yang sudah diperingkat bisa berpindah sebelum commit.

## Verifikasi dan kondisi peninjauan

Uji konkurensi memeriksa 100 order dan 10 driver melalui klaim bersamaan, polling greedy dan polling batched. Tinjau ulang ukuran halaman atau interval saat waktu tunggu naik atau banyak kandidat berpindah sebelum klaim.
