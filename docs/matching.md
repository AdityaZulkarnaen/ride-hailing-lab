# Matching dari lokasi menjadi penugasan

[Model data](database.md) · [Estimasi rute](routing.md) · [Bukti concurrency](testing.md)

## Contoh keputusan

Driver A berjarak 400 meter dari pickup, tetapi harus memutar selama 6 menit. Driver B berjarak 650 meter dengan ETA 3 menit. Bila keduanya valid, Tahap 2 memilih B. Angka ini ilustrasi untuk fixture pengujian. Tahap 1 memakai waktu garis lurus sehingga A bisa menang.

## Greedy per order

1. Worker membaca REQUESTED pada sesi aktif menurut requested_at lalu id. Setiap kueri halaman juga memeriksa apakah masih ada driver online tanpa order aktif. Jika seluruh armada sibuk, worker menunggu putaran berikutnya. Bila satu order tidak terjangkau, kursor halaman tetap maju agar order lain dapat dilayani. Ukuran halaman dan interval polling dapat dikonfigurasi.
2. Cari lokasi dalam radius menggunakan [Redis GEOSEARCH](https://redis.io/docs/latest/commands/geosearch/) dari longitude dan latitude pickup. Urutkan berdasarkan jarak, lalu ID untuk hasil seri. Ambil metadata posisi konsisten. Buang metadata hilang, waktu di masa depan dan umur di atas 30 detik.
3. Saring driver offline, sesi berbeda dan penugasan aktif menggunakan PostgreSQL. Terapkan batas kandidat setelah penyaringan. Jika halaman pertama penuh driver sibuk atau basi, perluas pencarian hingga radius habis atau kandidat valid mencukupi.
4. Hitung ETA driver menuju pickup di luar transaksi. Gunakan garis lurus pada Tahap 1 dan OSRM Table mulai Tahap 2. Di setiap kelompok (bawaan 10 kandidat terdekat), urutkan ETA terkecil, kemudian jarak lurus dan ID. Pencarian berhenti setelah satu klaim berhasil. Catat sumber estimasinya.
5. Coba klaim satu kandidat per transaksi menurut urutan tersebut. Jika semua sudah direbut, cari kandidat lain yang belum dicoba dalam radius. Jika habis, pertahankan REQUESTED dan jadwalkan pemeriksaan berikutnya.

## Transaksi klaim

- Hitung kembali jarak dari metadata setelah GEOSEARCH untuk menolak kandidat yang sudah keluar radius. Baca kembali posisi sebelum transaksi. Jika posisi berubah selama perhitungan ETA, lewati kandidat itu hingga putaran berikutnya. Simpan waktu observasi yang benar-benar dipakai.
- Kunci baris order sesuai run_id. Hentikan jika bukan REQUESTED. Kunci baris driver. Periksa status online dan ketiadaan order aktif. Trigger memeriksa sesi saat update.
- Periksa umur posisi pada operasi update setelah menunggu lock, memakai waktu aktual database seperti `clock_timestamp()`. Rentang sah adalah 0 sampai 30 detik inklusif. Snapshot yang kedaluwarsa tidak boleh dipakai meski pencarian awal berhasil.
- Ubah order dengan syarat status REQUESTED, simpan bukti ETA, tulis order.matched dan commit. Jika driver telah terambil atau index `orders_one_active_per_driver` berbenturan, rollback dan coba kandidat berikutnya dalam transaksi baru. Error lain harus dicatat dan diperlakukan sesuai penyebabnya.
- Jangan menahan lock saat memanggil Redis atau OSRM. Redis dan PostgreSQL tidak memakai transaksi bersama. Posisi bisa berubah sesaat setelah pembacaan. Batas umur snapshot diperiksa di database, sedangkan keunikan penugasan tetap mutlak.

## Mengapa klaim perlu diuji terpisah?

Index menjamin **maksimal** satu order aktif per driver. Itu belum membuktikan **tepat** 10 driver terpakai. Jika seluruh goroutine berhenti setelah kalah memperebutkan driver pertama, index tetap benar tetapi banyak driver menganggur. Karena itu pengujian juga menghitung jumlah MATCHED, driver unik, REQUESTED dan event.

## Pembanding Tahap 5

Kumpulkan order menunggu selama jendela batch terbatas. Gabungkan kandidat valid per order, hitung ETA, urutkan pasangan berdasarkan ETA, waktu permintaan, ID order dan ID driver. Ambil pasangan jika kedua pihak masih bebas. Validasi ulang dengan transaksi klaim yang sama. Pasangan yang gagal tetap dapat dicoba pada putaran berikutnya.

Strategi ini adalah greedy atas kumpulan pasangan dalam satu batch. Tidak ada jaminan solusi global optimum. Penundaan akibat menunggu batch masuk ke metrik latensi. Laporkan juga waktu tunggu order yang sulit dilayani agar rata-rata ETA rendah tidak menyembunyikan penumpang yang terus menunggu.
