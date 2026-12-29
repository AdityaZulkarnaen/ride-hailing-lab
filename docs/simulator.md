# Simulator backend

[API](api-design.md) · [Dashboard](ui-design.md) · [Rute](routing.md) · [Eksperimen](testing.md)

Simulator berada dalam worker. API menyimpan kontrol sesi dan menyediakan kontrak bisnis. Worker boleh membaca pengaturan dan menyimpan checkpoint internal. Pembuatan driver, update posisi, pembuatan quote, pemesanan, pickup, dan penyelesaian melewati HTTP seperti aksi pengguna. Pisahkan generator dan matching agar pengujian dapat mengaktifkan satu komponen saja.

## Kontrol

| State awal | Aksi | Hasil |
|---|---|---|
| READY | Start dengan jumlah driver, laju order per menit dan seed | RUNNING, buat armada awal sekali |
| RUNNING | Pause | PAUSED, hentikan generator, jam simulasi, pergerakan dan matching otomatis setelah aksi HTTP yang sudah diterima selesai |
| PAUSED | Start tanpa konfigurasi baru | RUNNING, lanjutkan sesi yang sama tanpa menggandakan driver |
| READY, RUNNING atau PAUSED | Reset | Arsipkan sesi, buat run_id baru berstatus READY, kosongkan tampilan dan pembangkit acak |
| RUNNING | Lonjakan di satu cell_id | Tambahkan laju sementara selama durasi simulasi tertentu |

Saat READY atau PAUSED, server menolak order baru. Pembatalan yang sah tetap tersedia. Pause menunggu aksi HTTP yang sedang diproses, sehingga dapat terjadi di tengah tick. Posisi tetap menua dan diabaikan setelah 30 detik. Saat dilanjutkan, matching dan pengiriman posisi berjalan independen.

Reset mengarsipkan sesi lama, membuat sesi READY baru dan mengganti namespace Redis. Header X-Run-Id melindungi sesi baru dari permintaan lama. PostgreSQL menjaga riwayat order dan outbox. Status PICKED_UP tidak dipaksa menjadi CANCELLED.

## Siklus per tick

1. [Worker](../backend/internal/simulator/engine.go) membaca sesi lewat HTTP. Saat pertama aktif, pulihkan checkpoint atau daftarkan armada. Seed terpisah menurut jenis titik dan indeks menjaga urutan tujuan patroli serta permintaan tetap dapat diulang.
2. Baca order aktif. Driver kosong berpatroli. MATCHED mengganti tujuan ke titik jemput. Saat tiba, panggil pickup. Setelah PICKED_UP arahkan ke tujuan, kemudian panggil complete. Pembatalan mengembalikan driver ke patroli.
3. Hitung target kumulatif `floor((tick + 1) × detik_per_tick × laju / 60)` dan kirim selisih lewat POST /orders. Laju 0 berarti pemesanan manual saja. Satu tick bawaan berdurasi satu detik. Faktor 12 mempercepat gerak kendaraan saja.
4. Simpan jumlah order buatan dan progres per driver di PostgreSQL. Satu proses worker mengelola generator. Crash antara pembuatan order dan penyimpanan checkpoint masih bisa mengulang permintaan. Seed menjamin input acak yang sama, sementara hasil matching bergantung pada urutan transaksi.

## Lonjakan dan tarif

Setelah mengirim posisi, worker memperbarui jendela harga bila interval sampel baru telah dimulai. Setiap permintaan otomatis menggunakan POST /quotes dan POST /orders dengan quote_id. Saat lonjakan aktif, generator tambahan memilih titik jemput dalam sel yang dipilih dan tujuan di sekitar pusat simulasi. Jadwal dimulai pada tick berikutnya dan berhenti pada end_tick. Faktor percepatan mobil tidak mengubah laju permintaan. Jeda menghentikan tick, sedangkan masa berlaku quote mengikuti jam database.

## Bergerak di jalan

Simpan geometri rute per tahap perjalanan. Hitung panjang kumulatif segmen. Gunakan fraksi waktu perjalanan untuk menentukan jarak sepanjang garis, cari segmen yang memuatnya lalu interpolasikan posisi pada segmen itu. Jangan menghubungkan titik awal dan akhir secara langsung jika rute jalan tersedia. Ketika OSRM gagal, tandai mode garis lurus pada data dan UI.

Kirim posisi secara berkala lewat endpoint lokasi dengan waktu observasi UTC, termasuk saat diam dalam sesi berjalan. Interval harus lebih pendek dari 30 detik. Tolak waktu masa depan dan abaikan pembaruan yang datang terlambat. ETA simulasi mencerminkan model kecepatan sederhana tanpa lalu lintas langsung.

## Reproduksi percobaan

Simpan seed, konfigurasi efektif, versi data OSRM, urutan input dan waktu relatif per aksi. Gunakan ulang daftar input untuk membandingkan algoritma. Bandingkan titik, waktu dan parameter. Abaikan UUID yang dihasilkan server. Waktu respons jaringan dan urutan transaksi dapat mengubah hasil meski input identik.
