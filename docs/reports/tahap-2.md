# Tahap 2 · Rute Jakarta, simulator dan dashboard

29 Desember 2026 · Kode aplikasi `34ff015` · [Build plan](../../BUILDPLAN.md) · [Cara menjalankan](../../README.md) · [Keluaran race detector](tahap-2-race.txt)

**AC-04, AC-05 dan AC-06 lulus dalam pengujian akhir.** Dua klik menghasilkan rute jalan. Worker memilih driver berdasarkan ETA jemput dan melanjutkan perjalanan saat browser ditutup. Simulasi tanpa data jalan menggunakan garis lurus dan menandainya di API dan UI.

## Lingkungan dan input

Windows PowerShell, Docker Desktop Linux amd64, Engine 29.2.1, Compose v5.0.2, 4 CPU dan sekitar 5,8 GiB untuk Docker. Go 1.25.14, PostgreSQL 17.12, Redis 7.4.12, Node.js 22.20.0, npm 10.9.3, Next.js 16.5.3 dan Chrome lokal melalui Playwright. Radius 3.000 m, 10 kandidat per kelompok, posisi maksimal 30 detik, kecepatan fallback 8 m/s. Tick, polling dan SSE masing-masing 1 detik. Faktor gerak 12. Sesi utama berisi 16 driver, laju 0, seed 42.

[Ekstrak Java Geofabrik](https://download.geofabrik.de/asia/indonesia/java/) versi java-261228.osm.pbf berukuran 901.296.243 byte dengan SHA256 `E8952E9A98F7163A289AEC1EEB32A44F41927B3EC1E8315468B2FBACA42671B7`. Potongan Jakarta 82.651.131 byte dalam direktori hasil 368.674.386 byte. Selisih waktu pembuatan direktori dan penulisan metadata sekitar 10 menit 9 detik, di luar unduhan dan penyimpanan image. Osmium complete_ways memakai kotak `106.65,-6.41,106.99,-6.05`. OSRM v5.27.1 memakai profil mobil dan algoritma MLD. Sumber data [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright).

## Perintah dan hasil akhir

Dari root repo dengan PBF lokal yang sudah diunduh, jalankan perintah berikut. Script juga menyediakan unduhan bila PBF belum tersedia. Profil routing dipakai untuk demo utama. Pengujian Go memakai proyek Compose terpisah. Semua perintah pemeriksaan akhir di bawah keluar dengan kode 0. Server Next berjalan terus sampai dihentikan.

```powershell
.\scripts\osrm\prepare.ps1
docker compose --env-file data/osrm/active.env --profile routing up -d --build
.\scripts\smoke.ps1

docker compose -p ride-hailing-test up -d --wait postgres redis
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'gofmt -w . && go vet -tags=integration ./... && go test -tags=integration -count=1 -v ./...'
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'go vet -tags=integration ./... && go test -race -tags=integration -count=3 -v ./...'
docker compose -p ride-hailing-test down

Set-Location frontend
npm.cmd run build
npm.cmd run check
npm.cmd run start -- --port 13000
# Terminal kedua, dalam frontend
npm.cmd run test:e2e
```

| Pemeriksaan | Hasil yang diamati |
|---|---|
| AC-01 sampai AC-03 | Suite integrasi tanpa race lulus dalam 7,120 detik. Suite akhir dengan race tiga kali lulus dalam 25,084 detik. Dua mode × tiga putaran masing-masing mencapai 100 order, 10 MATCHED, 10 driver unik, 90 REQUESTED, nol duplikasi dan 110 event. Transisi, persaingan klaim, posisi basi setelah lock serta rollback outbox lulus. |
| AC-04 · Table | [Tes integrasi](../../backend/tests/integration/simulation_test.go) memeriksa URL sumber driver dan tujuan pickup dengan Table terkontrol. Driver lebih jauh menang dalam 180 dibanding 360 detik. Saat server tes mati, kandidat tersisa mendapat pickup_is_estimate=true. Pengujian respons parsial, semua sel kosong, NoRoute, timeout dan 503 lulus. |
| AC-04 · OSRM lokal | Monas → Bundaran HI sejauh 4.012 m dalam 301 detik, 194 titik geometri. Table asli memberi 301,1 detik ke arah HI dan 289,7 detik untuk arah sebaliknya. Hasil ini menunjukkan pentingnya arah perjalanan. |
| AC-05 · browser | [Dua tes Chrome](../../frontend/e2e/booking.spec.ts) lulus dalam 16,3 detik pada 1366 × 768 dan 390 × 844. Klik peta, pratinjau OSRM, tombol pesan, driver, kontrol, atribusi, status order, putus dan sambung kembali berhasil. Jumlah marker kendaraan sama dengan jumlah driver. Pemeriksaan visual menemukan satu pin gabungan penumpang dan jemput setelah perbaikan. |
| AC-05 · perjalanan | Smoke test melewati REQUESTED, MATCHED, PICKED_UP dan COMPLETED versi 4 tanpa meminta perubahan status dari skrip. Setelah tab tes ditutup, pemeriksaan PostgreSQL sesi utama menemukan tujuh order COMPLETED versi 4 dengan pickup_estimator=osrm. |
| AC-06 · kontrol | Pada sesi uji terpisah reset menghasilkan run_id baru dan READY. Start, pause serta resume lewat UI merespons 200. Tick bertahan di 2 selama jeda 2,3 detik, lalu naik ke 6 setelah resume dan tab ditutup. Tes Go menjalankan dua tick dengan 3 driver, 60 order/menit dan seed 42. Dua order terbentuk, ID driver tetap saat worker dibuat ulang, sesi lama ditolak 409 dan arsip tetap bisa dibaca. |

Untuk memeriksa arah Table di jaringan Compose demo, perintah berikut mengukur tiga lokasi dalam dua arah.

```powershell
docker run --rm --network ride-hailing-lab_default redis:7.4-alpine wget -qO- 'http://osrm:5000/table/v1/driving/106.8272,-6.1754;106.823,-6.195;106.8305,-6.1768'
# durations = [[0,301.1,324],[289.7,0,238],[51.7,298.7,0]]
```

## Kegagalan, diagnosis dan pengujian ulang

- **Kompilasi dan integrasi awal gagal.** Handler httpapi.New belum tersambung. Fixture lama memilih sesi arsip sehingga permintaan ditolak. Fixture kini memilih sesi aktif, mengaktifkannya dan mengirim X-Run-Id. Pemeriksaan Table menggunakan RawQuery untuk memeriksa pemisah titik koma OSRM secara tepat. Assertion konkurensi tetap sama.
- **Race detector dua putaran gagal, exit 1.** Saat tes browser juga berjalan, TestLifecycle menerima HTTP 503 dan selesai dalam 28,50 detik. Penyebab pasti 503 belum terisolasi. Dua eksekusi terpisah masing-masing tiga putaran lulus dalam 26,995 dan 25,084 detik untuk paket integrasi. Batas waktu dan jumlah pemesan tetap. Log lengkap percobaan gagal tidak tersimpan.
- **Dua tes browser awal gagal, exit 1.** EventSource tidak langsung mendeteksi offline. Penanganan online/offline dan pemeriksaan 6,5 detik tanpa frame ditambahkan. Kedua viewport lulus setelah perubahan dan kembali lulus setelah build final.
- **Pemeriksaan tanpa OSRM awal gagal, exit 1.** Untuk mengisolasi gangguan, API uji berjalan di port 18082 dan Next dev di 13002. Dengan URL OSRM disetel dan server belum tersedia, respons memuat `osrm_timeout`, `straight_line`, `is_estimate=true`, 2.228 m, 279 detik dan dua titik. UI menampilkan “Perkiraan garis lurus”. Setelah `docker compose -p ride-hailing-test --env-file data/osrm/active.env --profile routing up -d osrm`, API yang sama kembali memakai OSRM tanpa restart. Namun saat layanan tidak tersedia, timeout berulang untuk rute tiap driver menunda tick pertama lebih dari 3,2 detik. Commit `8fd6053` langsung memilih StraightLine bila tidak ada dataset. Pengujian ulang tanpa dataset lulus dengan batas waktu sama. Gangguan OSRM saat profil routing aktif tetap bisa memperlambat tick.
- **Batas pengujian.** Tile sintetis dipakai di Chrome agar pengujian otomatis tidak membebani server publik. Ketersediaan tile internet belum diuji. Sumber produksi tetap OpenStreetMap dengan tautan atribusi. Jarak snapshot 4,01 km tergantung versi data.

## Keputusan dan batas tahap

[API](../api-design.md) mengharuskan X-Run-Id untuk penulisan sesi. [SSE](../adr/007-server-sent-events.md) mengirim daftar lengkap sehingga koneksi bisa pulih dengan satu snapshot. Beban jaringan bertambah sesuai jumlah entitas. Worker menyimpan checkpoint per tick. Crash setelah POST order sukses sebelum checkpoint masih bisa mengulang order generator. Matching memilih ETA terbaik di kelompok kandidat terdekat yang berhasil diklaim. Model waktu tempuh tidak memakai data kemacetan langsung.

Tahap ini berhenti setelah dashboard dan rute. Pricing, quote dan surge menunggu persetujuan Tahap 3.
