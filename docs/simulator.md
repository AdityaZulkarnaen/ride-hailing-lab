# Simulator backend

[API](api-design.md) · [Dashboard](ui-design.md) · [Rute](routing.md) · [Eksperimen](testing.md)

Simulator berada dalam worker. API menyimpan kontrol sesi dan menyediakan kontrak bisnis. Worker boleh membaca pengaturan dan menyimpan checkpoint internal. Pembuatan driver, update posisi, pemesanan, pickup, penyelesaian dan payment melewati HTTP seperti aksi pengguna. Pisahkan generator dan matching agar pengujian dapat mengaktifkan satu komponen saja.

## Kontrol

| State awal | Aksi | Hasil |
|---|---|---|
| READY | Start dengan jumlah driver, laju order per menit dan seed | RUNNING, buat armada awal sekali |
| RUNNING | Pause | PAUSED, hentikan generator, jam simulasi, pergerakan dan matching otomatis setelah pekerjaan berjalan selesai |
| PAUSED | Start tanpa konfigurasi baru | RUNNING, lanjutkan sesi yang sama tanpa menggandakan driver |
| READY, RUNNING atau PAUSED | Reset | Arsipkan sesi, buat run_id baru berstatus READY, kosongkan tampilan dan pembangkit acak |
| RUNNING | Lonjakan di satu cell_id | Tambahkan laju sementara selama durasi simulasi tertentu |

Saat READY atau PAUSED, nonaktifkan tombol pesan untuk sesi simulasi dan tolak order baru dari klien simulasi. Tahap 1 memakai sesi bawaan yang aktif tanpa kontrol simulator. Pembatalan yang sah tetap tersedia. Pause tidak mematikan pengiriman outbox, notifikasi atau jam kedaluwarsa quote. Posisi lama tetap menjadi basi. Saat melanjutkan, kirim pengamatan baru atas posisi terkini sebelum mengaktifkan matching.

Reset memperoleh lock eksklusif sesi. Pekerjaan lama mengirim run_id sebelumnya dan ditolak jika sesi sudah berubah. Pisahkan key Redis berdasarkan sesi dan bersihkan data sementara lama secara terbatas. Simpan order historis, pembayaran dan outbox. Status PICKED_UP tidak boleh dipaksa menjadi CANCELLED. Driver baru mendapat ID baru.

## Siklus per tick

1. Baca sesi aktif dan waktu simulasi. Gunakan generator acak dengan seed terpisah untuk posisi, tujuan dan order agar perubahan urutan matching tidak menggeser input permintaan.
2. Akumulasikan `orders_per_minute × elapsed_seconds / 60`. Buat sejumlah bagian bulat dan simpan pecahannya untuk tick berikut. Lonjakan memiliki akumulator tambahan dengan pickup dalam sel terpilih. Laju nol memungkinkan demo manual.
3. Gunakan titik daratan yang bisa dirutekan. Batasi percobaan mencari titik jalan dan catat kegagalan. Kirim order langsung pada Tahap 2. Sejak Tahap 3 buat satu quote per order dan teruskan quote_id ke API.
4. Baca order aktif. Driver tersedia berkeliling di jalan. Saat MATCHED, ganti rute ke pickup. Saat tiba kirim pickup lalu ikuti rute ke tujuan. Saat tiba di tujuan, perbarui lokasi, kirim complete dan sejak Tahap 4 payment. Jika order dibatalkan, hentikan rute jemput.
5. Simpan tick dan progres yang diperlukan untuk pemulihan. Setelah restart, cocokkan status order dan ID driver dengan API sebelum mengirim aksi lagi. Hindari mengulang permintaan tanpa memeriksa hasil ketika respons hilang.

## Bergerak di jalan

Simpan geometri rute per tahap perjalanan. Hitung panjang kumulatif segmen. Gunakan fraksi waktu perjalanan untuk menentukan jarak sepanjang garis, cari segmen yang memuatnya lalu interpolasikan posisi pada segmen itu. Jangan menghubungkan titik awal dan akhir secara langsung jika rute jalan tersedia. Ketika OSRM gagal, tandai mode garis lurus pada data dan UI.

Kirim posisi secara berkala lewat endpoint lokasi dengan waktu observasi UTC, termasuk saat diam dalam sesi berjalan. Interval harus lebih pendek dari 30 detik. Tolak waktu masa depan dan abaikan pembaruan yang datang terlambat. ETA simulasi mencerminkan model kecepatan sederhana tanpa lalu lintas langsung.

## Reproduksi percobaan

Simpan seed, konfigurasi efektif, versi data OSRM, urutan input dan waktu relatif per aksi. Gunakan ulang daftar input untuk membandingkan algoritma. Bandingkan titik, waktu dan parameter. Abaikan UUID yang dihasilkan server. Waktu respons jaringan dan urutan transaksi dapat mengubah hasil meski input identik.
