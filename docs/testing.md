# Strategi pengujian dan bukti kelulusan

[PRD](../PRD.md) · [Build plan](../BUILDPLAN.md) · [Format laporan](reports/README.md)

Dokumen ini menjelaskan pengujian yang harus dilakukan. Baca [laporan Tahap 1](reports/tahap-1.md), [hasil Tahap 2](reports/tahap-2.md), [hasil Tahap 3](reports/tahap-3.md), [hasil Tahap 4](reports/tahap-4.md), [hasil Tahap 5](reports/tahap-5.md) dan [tes konkurensi](../backend/tests/integration/concurrency_test.go) untuk bukti implementasi. Uji fungsi murni dengan tabel input dan jam terkendali. Gunakan PostgreSQL dan Redis sungguhan untuk bukti integrasi dan konkurensi. Gunakan OSRM lokal serta Kafka KRaft untuk pengujian alur layanan di proyek Compose terpisah. Stub terkontrol berguna untuk memicu respons rusak atau timeout.

## AC-01 · 100 order, 10 driver

**Susunan awal.** Pakai database uji terisolasi, jalankan migrasi asli dan siapkan sesi aktif. Buat 10 driver online berbeda dengan posisi segar di dalam radius semua pickup. Semua order dapat memilih driver yang sama sebagai pilihan pertama. Pastikan pencarian menjangkau 10 driver. Nonaktifkan gerakan, pembatalan otomatis dan penyelesaian agar driver tidak dilepas selama pengamatan. Mulai Tahap 3 siapkan 100 quote valid berbeda sebelum melepas pemesan.

1. Siapkan 100 goroutine yang menunggu sinyal mulai bersama. Lepaskan serentak untuk mengirim 100 permintaan pembuatan order. Tunggu seluruh respons, pastikan 100 berhasil dan menghasilkan 100 ID berbeda. Simpan setiap error.
2. Jalankan pengujian contention terarah dengan polling latar dimatikan. Setelah 100 order tersimpan, lepaskan 100 pemanggil fungsi matching produksi bersamaan, satu per order. Tanpa mutex global dalam harness. Kumpulkan semua hasil dan error. Ulangi skenario terpisah dengan worker polling nyata aktif sejak awal, pada fixture baru.
3. Beri tenggat tetap yang dicatat sebelum eksekusi. Untuk worker nyata, tunggu satu putaran penuh setelah semua permintaan masuk dan sistem berhenti membuat penugasan baru. Baca hasil akhir setelah pekerjaan berjalan selesai. Hindari sleep tetap sebagai satu-satunya sinkronisasi.
4. Periksa langsung di PostgreSQL dalam snapshot konsisten. Harus ada **100 order, tepat 10 MATCHED, 10 driver unik, 90 REQUESTED tanpa driver, 0 status lain dan 0 penugasan ganda**. Harus terdapat 100 order.requested dan 10 order.matched unik terkait sesi tersebut. Periksa juga tidak ada error yang tidak diharapkan.
5. Ulangi pada sesi uji bersih dan jalankan Go race detector bila lingkungan mendukung. Setiap percobaan wajib lulus. Simpan keluaran gagal meski percobaan selanjutnya berhasil.

Pisahkan tes index dengan dua transaksi yang mencoba menugaskan driver sama ke dua order berbeda. Tepat satu commit boleh sukses. Uji lagi saat order pertama PICKED_UP, lalu buktikan kapasitas kembali setelah COMPLETED atau pembatalan sah. Jangan mengganti pengujian ini dengan pemeriksaan keberadaan nama index.

## Matriks kasus lain

| ID | Cara memicu | Bukti wajib |
|---|---|---|
| AC-02 | Uji seluruh 25 pasangan dari lima status, pembatalan bersamaan dengan pickup, dua worker pada satu order | Hanya lima perpindahan sah. Status, versi, kapasitas dan event selaras |
| AC-03 | Posisi berumur 29,999 detik, 30 detik, 30,001 detik, waktu masa depan, hilang, atau basi setelah menunggu lock. Paksa insert outbox gagal | Dua umur pertama diterima pada jam terkendali, sisanya ditolak. Tidak ada perubahan parsial setelah rollback |
| AC-04 | Kandidat terdekat memiliki ETA lebih lama, Table sebagian kosong, timeout, NoRoute, kemudian OSRM lokal kembali hidup | ETA valid terkecil menang, fallback ditandai dan hasil pulih pada permintaan berikutnya |
| AC-05 | Dua klik peta, lihat penjemputan dan pengantaran, putuskan SSE lalu sambungkan kembali | Posisi mengikuti jalan, rute dan satuan benar, tidak ada marker ganda, atribusi terlihat di desktop serta layar kecil |
| AC-06 | Mulai dengan laju nol, jalankan generator, tutup browser, jeda, lanjut, reset lalu kirim update sesi lama | Backend terus berjalan tanpa tab, pause menghentikan tick, sesi lama ditolak, input terulang untuk seed sama. Periksa log jalur HTTP |
| AC-07 | Uji subtotal Rp19.000 × 1,5, minimum, pembulatan setengah, expiry saat menunggu lock, perubahan surge, 100 pemesan dengan satu quote dan rollback | Total Rp28.500 pada contoh, harga terkunci. Tepat satu order berhasil pada perebutan satu quote. Kegagalan transaksi tidak menghabiskan quote |
| AC-08 | Picu order di satu sel, ukur sel tetangga, supply nol, jendela kosong, data hilang, sampel berulang dan beban reda | EMA sesuai rumus, batas atas terjaga, statistik hilang ditandai dan sel pulih bertahap |
| AC-09 | Putus Kafka, restart publisher setelah ack sebelum penandaan, restart consumer setelah commit sebelum offset, replay event lawas dan payload rusak | Outbox bisa dikuras, satu notifikasi per penerima dan event, payload rusak terkarantina |
| AC-10 | Kirim paralel dengan kunci sama, ulangi kunci dengan order lain, gunakan dua kunci untuk order sama, putuskan respons setelah commit | Replay identik, konflik 409, maksimal satu sukses per order dan satu event per upaya tersimpan |
| AC-11 | Putar ulang skenario yang sama pada greedy dan batch, sisipkan gangguan pada waktu yang tercatat | Laporan mencakup pembanding, metrik, kesalahan dan bukti semua invariant |

## Pengujian Tahap 5

Jalankan [skrip eksperimen](../scripts/experiments/run.py) dan hitung ulang metrik dengan [metrics.py](../scripts/experiments/metrics.py). Gunakan stack uji sendiri. Simpan beban normal, lonjakan lokal dan kekurangan driver sebagai daftar waktu relatif dan koordinat. Tetapkan masa pemanasan, durasi, periode pemulihan dan jumlah pengulangan sebelum eksperimen. Jalankan strategi bergantian dengan mesin, kapasitas, profil rute, seed dan data yang setara. Catat semua pengulangan. Pisahkan hasil dengan dan tanpa fallback.

| Gangguan terkontrol | Selama gangguan | Setelah pulih |
|---|---|---|
| OSRM terputus | Flag perkiraan muncul | Permintaan baru memakai jalan |
| Redis terputus | Matching ditunda, quote baru yang memerlukan statistik gagal jelas | Posisi segar dan sampel baru dibangun ulang |
| Kafka terputus | Backlog outbox naik | Backlog turun tanpa notifikasi ganda |
| Worker restart | Order dan event tetap tersimpan | Pekerjaan dilanjutkan dan status tidak mundur |

Pantau waktu gangguan dimulai, layanan kembali siap, dan kondisi bisnis pulih. Jangan mematikan layanan di luar proyek uji. Periksa ulang kapasitas driver, transisi, quote, event dan pembayaran setelah setiap percobaan.

## Definisi metrik

| Metrik | Perhitungan |
|---|---|
| Match rate | Order kohor yang pernah MATCHED sampai akhir observasi dibagi semua order yang diterima dalam kohor |
| Average pickup ETA | Rata-rata estimasi driver ke pickup pada saat klaim berhasil |
| P95 matching latency | Persentil 95 dari matched_at dikurangi requested_at untuk order yang mendapat driver, termasuk waktu antre batch |
| Average waiting time | Rata-rata picked_up_at dikurangi requested_at untuk yang dijemput. Laporkan jumlah batal dan umur order tersisa terpisah |
| Driver utilization | Jumlah detik driver online yang terikat order aktif dibagi seluruh detik driver online |
| Throughput | Jumlah order yang masuk dan yang selesai per detik dilaporkan terpisah |
| Duplicate assignment | Jumlah interval penugasan aktif yang bertumpang tindih untuk driver sama. Target nol |
| Recovery time | Waktu sejak gangguan dihentikan hingga perilaku bisnis pulih sesuai tabel |

Catat ukuran sampel dan penyebut. Jika penyebut nol, tulis tidak tersedia. Sertakan juga error rate, fallback rate dan driver yang tidak pernah terpakai. Jangan menarik kesimpulan dari satu angka rata-rata.
