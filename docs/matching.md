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

## Greedy dan batched

Atur `strategy` di [matching.yaml](../configs/matching.yaml) lalu restart worker. `greedy` tetap bawaan. Strategi ini memproses order tertua dahulu, lalu berhenti setelah satu kelompok kandidat menghasilkan klaim. `poll_interval` menentukan jeda sesudah satu putaran.

Dengan `batched`, worker mengambil order yang sudah menunggu pada awal setiap halaman. Setelah putaran selesai, worker menunggu `batch_window`, bawaan satu detik. Waktu membaca kandidat dan menjalankan klaim ikut menambah jeda antarputaran. Kedua strategi langsung memeriksa antrean saat startup.

1. [Bangun pasangan](../backend/internal/matching/batch.go) untuk maksimal `page_size` order per halaman. Gunakan radius, batas umur dan estimator yang sama. `candidate_limit` membatasi satu panggilan Table. Semua kelompok dalam radius dipertimbangkan.
2. Urutkan pasangan menurut ETA, waktu permintaan, ID order dan ID driver. Pilih pasangan jika kedua pihak masih bebas. Jumlah pasangan P menentukan biaya memori O(P) dan pengurutan O(P log P).
3. Baca kembali posisi lalu jalankan transaksi klaim bersama. Hanya klaim yang berhasil menandai driver sibuk di memori. Jika kandidat berpindah atau diambil worker lain, pasangan berikutnya masih bisa menang. Order yang telah berubah status dilewati.
4. Lanjutkan ke halaman berikutnya. Order tersisa dicoba kembali pada putaran baru.

Ini algoritma greedy atas pasangan per halaman, tanpa jaminan optimum global. Pemilihan ETA terendah bisa menunda order yang jauh dari armada. Karena itu [eksperimen](reports/tahap-5.md) juga mengukur waktu tunggu, order tersisa dan latensi termasuk antrean. Untuk armada di atas 10 driver, pertimbangkan perbedaan jumlah kandidat yang dievaluasi. Eksperimen membatasi armada hingga enam driver sehingga keduanya mencakup seluruh kandidat yang valid.
