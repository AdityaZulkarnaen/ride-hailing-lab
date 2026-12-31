# Tahap 5 · Perbandingan matching dan pemulihan layanan

30–31 Desember 2026 WIB · [AC-11](../../PRD.md) · [Strategi](../matching.md) · [Ringkasan CSV](stage-5/benchmark/summary.csv) · [Regresi Go](stage-5/race.txt)

## Keputusan

**Pertahankan greedy sebagai bawaan.** Pada kedua pengulangan lonjakan, batched memberi ETA jemput rata-rata lebih pendek dan penumpang sedikit lebih cepat dijemput. Namun, order yang paling lama menunggu penugasan justru menunggu lebih lama. Kedua strategi mendapat jumlah penugasan dan penyelesaian yang sama di setiap pasangan uji.

- **Normal, enam driver.** Keduanya melayani seluruh enam order. Pada pengulangan pertama batched mengurangi ETA rata-rata dari 135,50 menjadi 124,50 detik, tetapi pada pengulangan kedua arahnya berbalik. Tidak ada keunggulan konsisten untuk ETA.
- **Kekurangan driver, dua driver.** Keduanya menugaskan lima dari enam order per percobaan. Satu penumpang belum mendapat driver setelah menunggu 7,850–7,865 detik saat observasi ditutup. Rata-rata waktu tunggu pada tabel hanya mencakup lima penumpang yang dijemput.
- **Lonjakan, enam driver.** Dari dua pengulangan per strategi, rata-rata ETA turun dari 171,00 menjadi 158,13 detik dan rata-rata waktu tunggu aktual dari 5,398 menjadi 5,201 detik. Rata-rata dua nilai P95 matching naik dari 6,81 menjadi 7,56 detik. P95 di sini adalah nilai maksimum per pengulangan karena sampel kecil. Angka tersebut tidak menunjukkan persentil gabungan.

## Metode

Revisi backend `9baab5c` dan skrip `330b48e`. Lingkungan lokal Windows, PowerShell, Python 3.13.7, Docker Desktop Linux 4 CPU dan 5,79 GiB, Docker Engine 29.2.1, Compose 5.0.2, Go 1.25.14, PostgreSQL 17.12, Redis 7.4.12, Kafka Native 3.9.1 KRaft, OSRM 5.27.1 mobil MLD, Node 22.20.0, Next.js 16.5.3 dan Chrome. Data Jakarta dari [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright) sesuai [persiapan Tahap 2](tahap-2.md). Metadata [benchmark](stage-5/benchmark/settings.json) dan [gangguan](stage-5/chaos/settings.json) mencakup hash PBF, area potong, konfigurasi dasar dan skenario.

- [Jadwal](../../scripts/experiments/scenarios.json) ditetapkan sebelum pengujian. Seed 42, laju otomatis nol, pemanasan dua tick, observasi 12 detik dan tambahan minimal tiga detik untuk pemrosesan pembayaran. Per sesi, skrip mengganti `strategy` dan `time_scale` pada salinan konfigurasi uji. Posisi awal menurut nama driver sama persis pada setiap pasangan yang dibandingkan. Order dibuat melalui HTTP dengan quote terpisah.
- Skenario normal dan kekurangan memakai enam permintaan dari detik 0 sampai 4,1. Skenario lonjakan memakai 12 permintaan di sekitar satu titik dengan target detik 0 dan 0,2. Urutan pengujian per skenario adalah greedy, batched, batched, greedy.
- Tick satu detik, gerak mobil dipercepat 90× pada stack uji agar beberapa perjalanan bisa selesai dalam jendela pengukuran. ETA berasal dari OSRM dalam detik perjalanan. Waktu matching dan waktu tunggu memakai selisih timestamp PostgreSQL dalam waktu nyata. Matching mencakup waktu antre, pencarian dan klaim.
- Jeda greedy dan batch masing-masing satu detik setelah setiap putaran. Maksimal 50 order per halaman, radius 3 km, 10 kandidat per panggilan Table. Kedua strategi berbagi aturan lokasi segar, transaksi PostgreSQL, index unik dan outbox. Lihat [ADR 004](../adr/004-matching-concurrency.md).
- [Perhitungan](../../scripts/experiments/metrics.py) membatasi metrik pada akhir observasi. P95 memakai peringkat pembulatan ke atas. Utilisasi membagi jumlah detik sibuk dalam jendela dengan jumlah driver × 12 detik. Semua driver pada awal kohor online. Data audit juga mencakup pekerjaan yang selesai sesudah jendela ditutup.

## Hasil per pengulangan

Klik nama skenario untuk melihat data mentah. Kolom waktu tunggu dihitung sejak permintaan hingga pickup. Kolom terakhir menghitung interval aktif yang bertumpang tindih pada driver yang sama.

| Skenario | Strategi | Ulangan | Matched/order | Match rate | P95 matching (ms) | ETA (s) | Tunggu (s) | Utilisasi | Selesai | Ganda |
|---|---|---|---|---|---|---|---|---|---|---|
| [normal](stage-5/benchmark/normal-1-greedy.json) | greedy | 1 | 6/6 | 100,00% | 954,67 | 135,50 | 2,543 | 39,58% | 6 | 0 |
| [normal](stage-5/benchmark/normal-1-batched.json) | batched | 1 | 6/6 | 100,00% | 989,40 | 124,50 | 2,483 | 37,95% | 6 | 0 |
| [normal](stage-5/benchmark/normal-2-batched.json) | batched | 2 | 6/6 | 100,00% | 1.028,45 | 135,50 | 2,569 | 39,55% | 6 | 0 |
| [normal](stage-5/benchmark/normal-2-greedy.json) | greedy | 2 | 6/6 | 100,00% | 987,54 | 126,83 | 2,655 | 38,17% | 6 | 0 |
| [shortage](stage-5/benchmark/shortage-1-greedy.json) | greedy | 1 | 5/6 | 83,33% | 5.893,10 | 139,20 | 4,849 | 89,96% | 4 | 0 |
| [shortage](stage-5/benchmark/shortage-1-batched.json) | batched | 1 | 5/6 | 83,33% | 6.138,40 | 139,20 | 4,882 | 87,88% | 4 | 0 |
| [shortage](stage-5/benchmark/shortage-2-batched.json) | batched | 2 | 5/6 | 83,33% | 6.155,58 | 139,20 | 4,902 | 87,58% | 4 | 0 |
| [shortage](stage-5/benchmark/shortage-2-greedy.json) | greedy | 2 | 5/6 | 83,33% | 5.977,50 | 139,20 | 4,921 | 89,60% | 4 | 0 |
| [spike](stage-5/benchmark/spike-1-greedy.json) | greedy | 1 | 12/12 | 100,00% | 6.849,21 | 171,00 | 5,393 | 75,93% | 10 | 0 |
| [spike](stage-5/benchmark/spike-1-batched.json) | batched | 1 | 12/12 | 100,00% | 8.032,40 | 153,67 | 5,195 | 66,51% | 10 | 0 |
| [spike](stage-5/benchmark/spike-2-batched.json) | batched | 2 | 12/12 | 100,00% | 7.093,89 | 162,58 | 5,207 | 66,01% | 10 | 0 |
| [spike](stage-5/benchmark/spike-2-greedy.json) | greedy | 2 | 12/12 | 100,00% | 6.780,34 | 171,00 | 5,403 | 76,08% | 10 | 0 |

- 96 order diterima, 92 mendapat driver dan dijemput, 80 selesai dalam jendela, nol pembatalan. Tidak ada request pembuatan quote atau order yang gagal pada benchmark. Nol fallback untuk 96 rute quote dan 92 ETA yang terukur. Kegagalan HTTP yang tidak diharapkan menghentikan skrip dan menyimpan catatan error.
- Throughput masuk dan selesai masing-masing 0,500 dan 0,500 order/detik pada beban normal, 0,500 dan 0,333 pada kekurangan, serta 1,000 dan 0,833 pada lonjakan. Satu driver tidak pernah terpakai pada setiap percobaan normal. Semua driver terpakai pada skenario lain.
- Sesudah masa tambahan, 88 pembayaran serta 464 event dan 464 notifikasi tercatat dalam 12 audit. [Kueri audit](../../scripts/experiments/audit.sql) dan [pemeriksaan riwayat](../../scripts/experiments/lab.py) tidak menemukan penugasan ganda, urutan status ilegal, lokasi basi, penggunaan ulang quote, quote kedaluwarsa, perubahan tarif, event hilang, duplikasi efek, atau pembayaran yang menyimpang. Uji batas, rollback dan perebutan kunci tetap diuji terpisah di Go.

## Gangguan terisolasi

Setiap kasus memakai sesi baru dengan enam driver, seed 42, dua tick pemanasan dan satu perjalanan Monas ke Bundaran HI. [Skrip](../../scripts/experiments/chaos.py) menghentikan satu layanan setiap kali. Batas pemulihan 60 detik per pemeriksaan. Waktu henti dihitung dari perintah stop hingga perintah start. Dua kolom berikutnya diukur sejak perintah start, termasuk waktu Compose dan interval pemeriksaan. Waktu siap adalah saat rute OSRM tersedia, Redis menjawab /ready, outbox Kafka kosong, atau tick worker kembali maju. Waktu pulih juga mensyaratkan perilaku bisnis yang dijelaskan di bawah tabel.

| Gangguan | Strategi | Status saat layanan mati | Henti (ms) | Siap (ms) | Pulih (ms) |
|---|---|---|---|---|---|
| [OSRM](stage-5/chaos/osrm-greedy.json) | greedy | MATCHED | 4431 | 4589 | 4602 |
| [OSRM](stage-5/chaos/osrm-batched.json) | batched | MATCHED | 4420 | 5059 | 5071 |
| [Redis](stage-5/chaos/redis-greedy.json) | greedy | REQUESTED | 7659 | 923 | 2315 |
| [Redis](stage-5/chaos/redis-batched.json) | batched | REQUESTED | 7740 | 1052 | 2262 |
| [Kafka](stage-5/chaos/kafka-greedy.json) | greedy | PICKED_UP | 4452 | 17032 | 17038 |
| [Kafka](stage-5/chaos/kafka-batched.json) | batched | PICKED_UP | 4515 | 17694 | 37240 |
| [Worker](stage-5/chaos/worker-greedy.json) | greedy | REQUESTED | 2808 | 2169 | 2180 |
| [Worker](stage-5/chaos/worker-batched.json) | batched | REQUESTED | 3054 | 2693 | 2712 |

- OSRM mati menghasilkan garis lurus bertanda perkiraan pada quote dan ETA jemput. Setelah pulih, rute dan quote berikutnya kembali memakai OSRM.
- Redis mati menyebabkan timeout pengiriman lokasi dan penolakan quote baru dengan HTTP 503 SURGE_UNAVAILABLE. Quote yang sudah terkunci tetap dapat dipesan. Pemulihan memerlukan sampel harga serta lokasi baru, quote baru dan penugasan order sebelumnya.
- Kafka mati menahan tiga event saat pemeriksaan dan menghasilkan delapan retry pada setiap uji. Setelah outbox kosong, skrip menunggu notifikasi pertama. Pada uji batched, butuh 19,546 detik tambahan. Satu observasi per strategi tidak cukup untuk mengaitkan selisih tersebut dengan algoritma matching.
- Worker dihentikan sebelum pemesanan. Saat dimulai kembali, worker harus melihat order yang tersimpan, melanjutkan tick dan menemukan driver. Uji ini tidak mencakup semua kemungkinan crash di tengah transaksi.
- Semua delapan perjalanan berakhir COMPLETED dengan lima notifikasi per order dan satu pembayaran sukses. Replay pembayaran memakai kunci simulator dan mengembalikan objek yang sama. Semua audit lulus.

## Reproduksi dan hasil regresi

Ikuti [petunjuk menjalankan eksperimen](../../README.md#compare-matching-strategies) dari root repo. Saat pengukuran awal, image dibangun dengan `docker compose -p ride-hailing-experiments -f compose.yaml -f scripts/experiments/compose.yaml --env-file data/osrm/active.env --profile routing build migrate`, lalu konfigurasi uji disiapkan dengan `configure("greedy")` dan `compose("up", "-d", "--no-build")` dari lab.py. Perintah `up` di bawah menggabungkan persiapan itu. Semua perintah memakai project terpisah dari demo.

```powershell
python -B -m unittest discover -s scripts/experiments -v
python -B scripts/experiments/run.py up
python -B scripts/experiments/run.py benchmark
python -B scripts/experiments/metrics.py data/experiments/benchmark-20261230-231522
python -B scripts/experiments/run.py chaos
powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1 -BaseUrl http://127.0.0.1:18085
```

Folder hasil baru memakai timestamp saat dijalankan. Ganti nama folder pada perintah metrics. Sebelum smoke test, reset sesi eksperimen ke READY. Selesai pengujian frontend, jalankan `python -B scripts/experiments/run.py down`. Volume tetap tersimpan.

```powershell
docker compose -p ride-hailing-test up -d --wait postgres redis kafka
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'go vet -tags=integration,kafka ./... && go test -tags=integration,kafka -race -count=3 -v ./...'
docker compose -p ride-hailing-test down
Set-Location frontend
npm.cmd run build
npm.cmd run check
npm.cmd run start -- --port 13000
```

Terminal frontend terpisah untuk dashboard uji. Server produksi memakai demo utama. Chrome memakai server dev yang tersambung ke port 18085 dan tile SVG sintetis.

```powershell
$env:API_URL='http://127.0.0.1:18085'
npm.cmd run dev -- --webpack --port 13005
# Terminal frontend lain
$env:LAB_URL='http://127.0.0.1:13005'
npm.cmd run test:e2e -- --output=test-results/stage5

# Di salinan data/experiments/configs/events.yaml, set payment_scenario
# menjadi fail_first dan restart API proyek eksperimen sebelum tes retry.
$env:LAB_FAIL_FIRST='1'
npm.cmd run test:e2e -- --grep "Trip receipt" --output=test-results/stage5-retry

# Reset sesi uji agar READY.
$env:LAB_SPIKE_TEST='1'
npm.cmd run test:e2e -- --grep "Demand spike" --output=test-results/stage5-spike
```

| Pemeriksaan | Hasil aktual | Status |
|---|---|---|
| Benchmark | 12 dari 12 rekaman lengkap. Proses terminal berakhir selama jeda sesi sehingga kode keluar awal tidak terekam. Pemeriksaan ulang seluruh data dengan metrics.py berhasil | Lulus verifikasi, exit 0 |
| Unit test metrik | Tiga tes untuk cutoff, penyebut nol dan status ilegal | Lulus, exit 0 |
| Gangguan | 8 dari 8 kasus pulih serta lulus audit | Lulus, exit 0 |
| Go vet dan race detector | Satu putaran awal dengan 33 tes tingkat atas, integrasi 22,493 detik. Tiga putaran akhir, 99 kelulusan, tanpa skip atau race, integrasi 79,885 detik | Lulus, exit 0 |
| Konkurensi | 3 mode × 3 putaran akhir. Setiap mode menghasilkan 100 order, 10 MATCHED, 10 driver unik, 90 REQUESTED, nol ganda dan 110 event. Tes lain memeriksa ETA, urutan seri, grup tambahan dan halaman berikutnya | Lulus |
| Smoke test batched | 16 driver, seed 42, laju nol. Monas ke Bundaran HI 4.012 m, 301 detik, Rp16.284, COMPLETED versi 4, SUCCEEDED, replay identik dan lima notifikasi | Lulus, exit 0 |
| Next.js dan TypeScript | Build produksi dan tsc selesai | Lulus, exit 0 |
| Playwright standar | 7 tes dalam 41,5 detik termasuk zoom, reconnect dan bukti pembayaran | Lulus, exit 0 |
| Playwright tambahan | Retry pembayaran lulus dalam 15,7 detik. Lonjakan 30 order lulus dalam 1,1 menit. Harga lama Rp16.284, harga baru Rp39.220 dengan pengali 2,4085× | Lulus, exit 0 |

Docker Desktop sempat tidak aktif saat pekerjaan dilanjutkan pada 31 Desember. Setelah daemon kembali siap, uji gangguan memakai stack eksperimen dengan PBF dan profil yang sama. Kesalahan koneksi selama pemadaman disengaja. Hasil uji gangguan dipisahkan dari angka benchmark.

## Batas interpretasi

Dua pengulangan per skenario dan satu uji per gangguan untuk tiap strategi hanya memberi bukti lokal. Pengiriman HTTP dilakukan berurutan, termasuk ketika beberapa order dijadwalkan bersamaan. Keterlambatan mulai request maksimal 6,3 ms pada beban normal dan kekurangan, serta 420 ms pada lonjakan. Jadwal dan titik sama, waktu tiba aktual berbeda. UUID, fase polling, pergerakan setelah penugasan dan beban mesin juga bisa mengubah hasil.

Simulasi pendek ini tidak mengukur daya tampung produksi, toleransi kegagalan seluruh cluster atau dampak armada melebihi satu kelompok kandidat. Layanan eksternal, pembayaran sungguhan dan tile publik tidak ikut diuji. Tidak ada perubahan kontrak pemesanan atau kewajiban mengganti strategi demo.
