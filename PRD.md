# PRD — Ride-Hailing Lab

[Beranda](README.md) · [Rencana implementasi](BUILDPLAN.md) · [Pengujian](docs/testing.md)

## Masalah dan pengguna

Jarak di peta bisa menyesatkan saat jalan satu arah memisahkan driver dari penumpang. Saat banyak order masuk, dua permintaan juga bisa memilih driver yang sama. Lab ini memungkinkan pengembang menunjukkan cara sistem menangani kedua masalah tersebut dan mengukur hasilnya.

| Pengguna | Pekerjaan yang ingin diselesaikan |
|---|---|
| Penumpang simulasi | Memeriksa perjalanan dan harga sebelum memesan, mengikuti status, membatalkan jika masih boleh |
| Operator | Mengatur beban, memicu lonjakan, menjeda dan mengulangi percobaan |
| Pengembang atau pewawancara | Menelusuri transaksi dari klik sampai event, membuktikan konsistensi dan membandingkan strategi |

## Lingkup

Satu lingkungan lokal menjalankan satu simulasi aktif di wilayah Jakarta yang dapat dikonfigurasi. Gunakan profil mobil, data sintetis, harga IDR dan waktu tampilan Asia/Jakarta. Semua hasil bersifat simulasi. Autentikasi pengguna publik, perjalanan nyata, tarif komersial, lalu lintas langsung, penagihan sungguhan dan aplikasi driver seluler berada di luar lingkup.

## Perjalanan pengguna

Operator memulai 10 driver dengan laju order otomatis nol. Pengguna memilih dua titik di peta. Sistem menampilkan garis rute, jarak, estimasi waktu perjalanan dan harga yang berlaku sampai waktu tertentu. Setelah pengguna memesan, kartu order menampilkan waktu tunggu dan, setelah mendapat driver, ETA jemput terpisah dari durasi perjalanan. Ketika driver tiba, penumpang naik. Di tujuan, order selesai dan hasil pembayaran simulasi terlihat.

Jika seluruh driver sibuk, order tetap menunggu dan dapat dibatalkan. Jika quote kedaluwarsa, pengguna melihat penawaran baru sebelum mengonfirmasi. Jika OSRM gagal, pengguna melihat penanda perkiraan. Putusnya koneksi dashboard tidak menghentikan simulasi backend.

## Kriteria penerimaan

ID yang sama dipakai di [strategi pengujian](docs/testing.md). Setiap hasil harus bisa diperiksa melalui API, data tersimpan atau interaksi UI.

| ID | Tahap | Perilaku yang diterima |
|---|---|---|
| AC-01 | 1 | 100 order serentak dengan 10 driver segar dan terjangkau menghasilkan tepat 10 MATCHED untuk 10 driver berbeda dan 90 REQUESTED |
| AC-02 | 1 | Semua transisi ilegal ditolak, pembatalan hanya dari REQUESTED dan MATCHED, driver bebas setelah selesai atau batal |
| AC-03 | 1 | Lokasi berumur lebih dari 30 detik tidak ikut penugasan. Kegagalan menulis outbox membatalkan seluruh transaksi |
| AC-04 | 2 | OSRM memilih ETA jemput tercepat di antara kandidat valid. Kegagalan OSRM memberi hasil garis lurus bertanda perkiraan |
| AC-05 | 2 | Dua klik menghasilkan rute, jarak dan durasi. Peta beratribusi menampilkan pergerakan di jalan, penumpang dan order aktif melalui SSE serta pulih setelah tersambung kembali |
| AC-06 | 2 | Jumlah driver, laju order, seed, mulai, jeda, lanjut dan reset bekerja. Simulator menggunakan endpoint bisnis yang sama dengan UI |
| AC-07 | 3 | Tarif rupiah sesuai rumus, minimum, dan rincian. Quote tidak berubah selama berlaku, hanya dapat dipakai sekali termasuk saat balapan transaksi |
| AC-08 | 3 | Lonjakan terarah menghasilkan order nyata dalam simulasi. Sel berwarna menampilkan pengali yang dihaluskan, dibatasi dan berangsur turun setelah beban reda |
| AC-09 | 4 | Event tersimpan tetap terkirim setelah worker pulih. Pengiriman ulang tidak menggandakan notifikasi |
| AC-10 | 4 | Payment memakai Idempotency-Key. Pengulangan identik mengembalikan hasil awal. Kunci sama dengan input berbeda ditolak |
| AC-11 | 5 | Greedy dan batched matching diuji pada masukan setara, termasuk kegagalan layanan, disertai laporan hasil terukur dan pemeriksaan invariant |

## Prioritas dan batas interpretasi

Konsistensi penugasan, harga, dan pembayaran harus bertahan saat layanan pendukung gagal. Latensi dan utilisasi diukur setelah aturan itu terbukti. Tidak ada klaim throughput atau ambang performa sebelum baseline tersedia. Seed mengendalikan input acak. Urutan eksekusi transaksi bersamaan masih dapat berbeda.

Tahap 1–2 memakai pemesanan langsung dengan koordinat untuk menguji alur dasar. Sejak Tahap 3 seluruh klien wajib melalui quote, termasuk simulator dan pengujian melalui HTTP. Detail perubahan ada di [kontrak API](docs/api-design.md).
