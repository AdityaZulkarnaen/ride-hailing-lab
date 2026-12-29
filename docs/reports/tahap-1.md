# Tahap 1 · Core order dan matching

29 Desember 2026 · Kode aplikasi `8b82645` · [Build plan](../../BUILDPLAN.md) · [Jalankan lokal](../local-development.md)

**AC-01, AC-02 dan AC-03 lulus pada revisi akhir.** Worker berhasil memasangkan 10 driver berbeda dengan 10 dari 100 order serentak. Sebanyak 90 order tetap menunggu. PostgreSQL menyimpan 100 event permintaan dan 10 event penugasan. Tidak ada driver yang mendapatkan dua order aktif.

## Lingkungan dan cara reproduksi

Windows PowerShell, Docker Desktop Linux amd64, Docker Engine 29.2.1, Compose v5.0.2, 4 CPU dan sekitar 5,8 GiB RAM tersedia untuk Docker. Container menggunakan Go 1.25.14, PostgreSQL 17.12 dan Redis 7.4.12. Input sintetis tetap berada di Jakarta tanpa generator acak atau dataset OSRM. [Konfigurasi matching](../../configs/matching.yaml) memakai radius 3.000 meter, maksimal 10 kandidat per kelompok, umur lokasi 30 detik, halaman 50 order, interval polling 1 detik dan kecepatan 8 m/s.

Dari root proyek, siapkan database uji lalu lakukan pemeriksaan. Semua perintah berikut berhasil dengan exit code 0 pada pemeriksaan akhir.

```powershell
docker compose -p ride-hailing-test up -d --wait postgres redis
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'gofmt -w . && go vet -tags=integration ./...'
docker compose -p ride-hailing-test run --rm tools
docker compose -p ride-hailing-test run --rm tools go test -race -tags=integration -count=3 -v ./...
```

Perintah gofmt memformat sumber Go di direktori backend. Untuk memeriksa tanpa mengubah berkas, gunakan `gofmt -l .`. Tes biasa menyelesaikan paket integrasi dalam 6,785 detik. Tiga pengulangan dengan race detector menyelesaikan paket integrasi dalam 22,162 detik tanpa laporan data race.

## AC-01 · Perebutan driver

[Tes konkurensi](../../backend/tests/integration/concurrency_test.go) memakai server HTTP Go pada port uji acak dengan handler produksi dan PostgreSQL serta Redis sungguhan. Setiap skenario punya schema dan run_id baru. Pengujian pertama melepaskan 100 pemesan bersama, lalu 100 pemanggil matching bersama. Pengujian kedua menjalankan loop polling produksi sejak sebelum pembuatan order. Loop berjalan dalam proses tes agar error dan akhir setiap putaran bisa diamati. Pengujian proses Docker terpisah ada di bagian smoke test.

| Ulangan dengan race detector | Klaim serentak | Polling worker | MATCHED per skenario | REQUESTED per skenario | Driver unik | Duplikasi |
|---|---:|---:|---:|---:|---:|---:|
| 1 | 1,56 s | 3,33 s | 10 | 90 | 10 | 0 |
| 2 | 1,18 s | 3,32 s | 10 | 90 | 10 | 0 |
| 3 | 1,30 s | 3,36 s | 10 | 90 | 10 | 0 |

Keenam subtes mencetak hasil berikut dari satu snapshot PostgreSQL per skenario.

```text
total=100 MATCHED=10 unique_drivers=10 REQUESTED=90 duplicate_assignments=0 requested_events=100 matched_events=10 events=110
```

Durasi di atas mencakup persiapan dan sinkronisasi tes. Gunakan angka tersebut untuk reproduksi, tanpa menyamakannya dengan latensi matching pengguna.

## AC-02 dan AC-03 · Integritas transaksi

| Tes | Bukti |
|---|---|
| TestTransitions dan TestLifecycle | Seluruh 25 pasangan status diperiksa. Lima perpindahan sah. Pembatalan setelah pickup dan driver yang salah ditolak |
| TestCancelVersusPickup | Dua klaim untuk order sama menghasilkan satu penugasan. Dari pickup dan pembatalan serentak hanya satu berhasil |
| TestDriverIndexUnderContention | Dua transaksi SQL di luar layanan berebut driver. Satu commit berhasil, lainnya gagal karena index unik. PICKED_UP tetap mengunci kapasitas dan COMPLETED melepaskannya |
| TestLocationAge dan TestStaleAfterLockWait | Umur tepat 30 detik diterima saat jam terkendali. Posisi awal 29 detik menjadi basi saat transaksi benar-benar menunggu lock. Klaim ditolak |
| TestFilterLocationsAndRetry | Driver offline, posisi masa depan, kedaluwarsa, terlambat dan metadata hilang tidak menghasilkan penugasan keliru |
| TestOutboxFailureRollsBack | Constraint uji menggagalkan insert outbox. Pembuatan, klaim dan pembatalan gagal dengan satu order awal tetap REQUESTED versi 1 dan satu event |
| TestPollingResumesAfterCapacityReturns | Order jauh di halaman pertama tidak memblokir order dekat. Setelah pembatalan, driver menerima order menunggu |
| TestDriverMovedBeyondRadius | Posisi terbaru di luar radius tidak boleh dipilih walau indeks GEO masih mengembalikan ID lama |

Lihat [tes integrasi siklus order](../../backend/tests/integration/lifecycle_test.go) untuk pengaturan setiap kasus.

## Smoke test proses Docker

```powershell
docker compose up -d --build
Invoke-RestMethod http://127.0.0.1:18080/ready -TimeoutSec 5
.\scripts\smoke.ps1
docker compose exec -T postgres psql -U ride -d ride -c "SELECT event_type, count(*) FROM outbox GROUP BY event_type ORDER BY event_type;"
```

API mengembalikan ready. Worker terpisah memilih driver dengan estimator straight_line. Perjalanan berakhir COMPLETED versi 4. Setelah dua perjalanan berhasil, database demo menyimpan masing-masing dua order.requested, order.matched, order.picked_up dan order.completed. Riwayat demo dipertahankan. Kumpulan data tes konkurensi terpisah.

## Masalah yang ditemukan dan diperbaiki

- Windows menolak bind ke port host 8080. Port bawaan host dipindah ke 18080 dengan akses loopback, port container tetap 8080.
- Tes tambahan `TestDriverMovedBeyondRadius` awalnya gagal dengan `outside radius: got MATCHED, want REQUESTED`. Worker kini memeriksa lagi jarak dari metadata posisi sebelum menghitung ETA. Tes yang sama kemudian lulus.
- Satu ulangan `go test -race -tags=integration -count=2 -v ./...` gagal pada polling dengan `context deadline exceeded`. Pengujian berikutnya tetap menggunakan tenggat 20 detik, 100 order, 10 driver dan semua assertion semula. Kueri halaman kini menghindari pencarian per order saat semua driver sibuk. Tes tambahan memeriksa pekerjaan berlanjut ketika kapasitas kembali. Tiga pengulangan penuh berikutnya lulus. Tidak ada bukti yang mengisolasi seluruh penyebab keterlambatan host.
- Satu smoke test mendapat HTTP 400 INVALID_REQUEST saat mengirim lokasi dari host. Driver uji yang telanjur dibuat dinonaktifkan. Jam host dan container bisa berbeda. Skrip kini memakai server_time dari API untuk posisi sintetis. Pemeriksaan waktu masa depan tetap berlaku. Uji ulang berhasil.

## Keputusan dan batas tahap

Worker melakukan polling untuk memudahkan pengamatan alur pesanan. Transaksi PostgreSQL tidak menunggu jaringan Redis atau routing. Akibatnya posisi masih dapat berubah sesudah pembacaan terakhir. Waktu observasi diperiksa ulang dalam transaksi dan index melindungi keunikan driver. Migrasi memakai runner SQL sederhana yang hanya mendukung migrasi maju. Event belum dipublikasikan. Peta, pergerakan otomatis dan rute jalan merupakan lingkup Tahap 2.
