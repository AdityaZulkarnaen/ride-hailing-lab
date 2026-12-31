# Build plan — Ride-Hailing Lab

[PRD](PRD.md) menetapkan perilaku. [Strategi pengujian](docs/testing.md) menetapkan bukti kelulusan. Setiap tahap bergantung pada tahap sebelumnya. Tandai pekerjaan selesai hanya setelah diverifikasi.

## Tahap 0 · Rancangan

- [x] Susun README, PRD, AGENTS dan build plan.
- [x] Dokumentasikan arsitektur, skema, API, domain, peta, simulasi dan lingkungan lokal.
- [x] Catat tujuh keputusan arsitektur, skenario uji dan format pelaporan.
- [x] Periksa tautan internal, kontrak, contoh perhitungan dan keselarasan kriteria. Lihat [hasil Tahap 0](docs/reports/tahap-0.md).

**Batas tahap** Serahkan dokumen dan hasil pemeriksaan. Tunggu persetujuan untuk implementasi.

## Tahap 1 · Konsistensi order dan matching

**Prasyarat** Rancangan disetujui. Siapkan lingkungan [pengembangan lokal](docs/local-development.md).

- [x] Inisialisasi Go module, API, worker, konfigurasi, log, health check, Dockerfile dan Compose PostgreSQL/Redis.
- [x] Buat migrasi driver, order dan outbox. Uji migrasi dari database kosong dan periksa partial unique index dengan dua transaksi.
- [x] Implementasikan pendaftaran driver, ketersediaan, update lokasi bertimestamp dan pencarian GEOSEARCH.
- [x] Buat endpoint order sementara, transisi bersyarat, outbox dan pengujian rollback.
- [x] Pasang estimator garis lurus, matching greedy, retry kandidat ketika bentrok dan pemrosesan ulang order menunggu.
- [x] Jalankan unit, integrasi dan concurrency test dengan database sungguhan, lalu race detector jika didukung.
- [x] Catat hasil aktual, trade-off dan instruksi menjalankan di README serta laporan tahap.

[Hasil pemeriksaan Tahap 1](docs/reports/tahap-1.md) mencakup kegagalan awal, perbaikan, uji proses Docker serta tiga ulangan dengan race detector.

**Lulus AC-01, AC-02, AC-03** bila 100 order serentak menghasilkan tepat 10 MATCHED untuk 10 driver berbeda, 90 REQUESTED, nol duplikasi, dan seluruh pemeriksaan transisi, batas 30 detik serta rollback lulus.

## Tahap 2 · Rute dan dashboard

**Prasyarat** Kontrak order dan matching Tahap 1 stabil.

- [x] Siapkan script unduh, pemotongan data Jakarta, preprocessing profil mobil, container OSRM dan uji rute lokal.
- [x] Tambahkan implementasi OSRM pada TravelTimeEstimator, tabel ETA ke pickup, bentuk rute dan fallback bertanda.
- [x] Implementasikan kontrol simulator, generator order HTTP, pergerakan mengikuti jalan, snapshot dan SSE.
- [x] Buat frontend Next.js, Tailwind, TypeScript dan Leaflet. Tambahkan atribusi, klik titik, pratinjau, tombol pesan, order aktif, penumpang, driver dan indikator koneksi.
- [x] Uji kasus jalan satu arah, OSRM mati, reconnect, jeda dan reset. Jalankan regresi, build frontend, tes interaksi peta, perbarui README dan laporan.

**Lulus AC-04, AC-05, AC-06** bila driver dengan ETA valid paling kecil terpilih, demo berjalan dengan browser ditutup lalu dibuka, dan kegagalan routing ditandai di API serta UI.

[Hasil pemeriksaan Tahap 2](docs/reports/tahap-2.md) mencakup rute Jakarta, kegagalan dan pemulihan OSRM, kontrol, browser dan regresi konkurensi.

## Tahap 3 · Harga dan permintaan

**Prasyarat** Rute, timestamp dan kontrol simulasi sudah tersedia.

- [x] Tambahkan konfigurasi harga, grid, sampel Redis, EMA, tarif minimum dan pembulatan integer.
- [x] Migrasikan data lama sesuai [rencana skema](docs/database.md). Tambahkan quote terkunci dengan expiry dan konsumsi atomik.
- [x] Alihkan API, UI, simulator dan fixture ke quote_id. Hilangkan jalur pemesanan langsung untuk order baru.
- [x] Tampilkan rincian harga, hitung mundur, zona berwarna dan pengali. Hubungkan pemicu lonjakan dengan generator backend.
- [x] Uji harga, batas waktu, penggunaan quote serentak, pemulihan surge dan regresi 100 order dengan 100 quote berbeda. Perbarui README dan laporan.

**Lulus AC-07, AC-08** bila harga terkunci dapat ditelusuri ke komponennya, satu quote hanya menghasilkan satu order dan pengali merespons perubahan beban tanpa melewati batas.

[Hasil pemeriksaan Tahap 3](docs/reports/tahap-3.md) memuat pengujian quote, surge, tampilan bahasa Inggris dan regresi konkurensi.

## Tahap 4 · Pengiriman event dan pembayaran

**Prasyarat** Outbox sejak Tahap 1 dan tarif terkunci sejak Tahap 3.

- [x] Tambahkan Kafka mode KRaft ke Compose, topik berversi, publisher, retry, pemantauan backlog dan jalur penanganan pesan gagal.
- [x] Simpan deduplikasi dan notifikasi secara atomik. Uji replay setelah restart termasuk event lama.
- [x] Tambahkan endpoint payment simulasi, penyimpanan Idempotency-Key, hasil tetap, validasi nominal dari order dan event hasil pembayaran.
- [x] Uji pemadaman broker, duplikasi dan kegagalan di antara commit dan acknowledgement. Jalankan regresi, perbarui README dan laporan.

**Lulus AC-09, AC-10** bila antrean terkirim setelah pemulihan, notifikasi unik dan retry pembayaran tidak menggandakan efek.

[Hasil pemeriksaan Tahap 4](docs/reports/tahap-4.md) mencakup pemulihan broker, replay, pembayaran bersamaan dan pengujian browser.

## Tahap 5 · Percobaan terukur

**Prasyarat** Alur lengkap stabil dengan strategi greedy sebagai pembanding.

- [x] Tambahkan strategi batch dengan mekanisme klaim yang sama. Simpan konfigurasi, input skenario, seed dan versi peta.
- [x] Bandingkan beban normal, kekurangan driver dan lonjakan terarah pada masukan yang sama.
- [x] Uji gangguan OSRM, Redis, Kafka serta restart worker di lingkungan uji terisolasi. Verifikasi pemulihan dan seluruh invariant.
- [x] Jalankan regresi lengkap. Simpan data mentah, ringkasan metrik, keterbatasan, langkah reproduksi dan kesimpulan di [laporan](docs/reports/README.md). Perbarui README.

**Lulus AC-11** bila kedua strategi dapat dibandingkan secara adil dan setiap klaim didukung hasil aktual. Strategi batch boleh kalah. Laporkan hasilnya apa adanya.

[Hasil pemeriksaan Tahap 5](docs/reports/tahap-5.md) memuat 12 percobaan matching, delapan uji gangguan, audit dan regresi. Greedy tetap bawaan.

## Penutupan setiap tahap

Tulis apa yang berubah, cara kerja, perintah yang benar-benar dijalankan dan hasil per kriteria. Catat kendala serta keputusan yang perlu ditinjau. Hentikan pekerjaan sampai ada persetujuan untuk tahap berikutnya.
