# Tahap 4 · Kafka, notifikasi dan pembayaran

30 Desember 2026 WIB · [PRD](../../PRD.md) AC-09 dan AC-10 · [Rencana](../../BUILDPLAN.md) · [Output race detector](tahap-4-race.txt)

## Lingkungan dan keputusan

Windows, PowerShell, Docker Desktop Linux 4 CPU dan 5,79 GiB, Engine 29.2.1, Compose 5.0.2, Go 1.25.14, PostgreSQL 17.12, Redis 7.4.12, apache/kafka-native:3.9.1 KRaft, Node 22.20.0, Next.js 16.5.3 dan Chrome. OSRM v5.27.1 memakai dataset Jakarta yang sudah disiapkan pada [Tahap 2](tahap-2.md). Browser memakai tile SVG lokal. Demo memakai seed 42, 16 driver dan laju nol.

- `204ed67` menyimpan hasil pembayaran simulasi, respons HTTP dan event dalam satu transaksi. Kunci yang sama mengembalikan hasil semula. Index parsial melindungi satu sukses per order.
- `2ca39d9` menambahkan satu publisher dan consumer di worker. Keduanya memakai [pengaturan event](../../configs/events.yaml) dengan batch 25, polling 500 ms, timeout 4 detik dan backoff maksimum 15 detik. Consumer menyimpan notifikasi dan deduplikasi bersama sebelum commit offset.
- UI membaca pembayaran langsung dari API dan memperbarui riwayat ketika jumlah notifikasi sesi berubah di SSE. Kafka yang lambat dapat menunda riwayat. Pengguna tetap bisa mengetahui hasil upaya pembayaran.

## Pengujian backend

Dari root repo, mulai dengan Docker aktif. Compose membuat database uji terpisah. Setiap tes memakai schema dan namespace sendiri. TestKafkaReplay juga membuat topik dan grup unik.

```powershell
docker compose -p ride-hailing-test up -d --wait postgres redis kafka
docker compose -p ride-hailing-test run --rm --no-deps tools sh -ec 'go vet -tags=integration,kafka ./... && go test -tags=integration,kafka -count=1 -v ./...'
docker compose -p ride-hailing-test run --rm --no-deps tools go test '-tags=integration,kafka' -race -count=3 -v ./...
docker compose -p ride-hailing-test down
```

| Pemeriksaan | Hasil aktual | Status akhir |
|---|---|---|
| Vet dan satu putaran Go | 30 tes tingkat atas, paket integrasi 27,297 detik | Lulus, exit 0 |
| Race detector | 90 kelulusan tingkat atas dalam tiga putaran, paket integrasi 49,297 detik, tanpa skip atau laporan race | Lulus, exit 0 |
| 100 order dan 10 driver | Kedua mode concurrent_claims dan polling_worker di tiap putaran menghasilkan 10 MATCHED, 10 driver unik, 90 REQUESTED, nol penugasan ganda dan 110 event | Lulus |
| Regresi quote | 100 permintaan untuk satu quote menghasilkan 1 order dan 99 konflik dengan ID yang sama | Lulus |
| TestPaymentKeys | 100 respons HTTP 201 identik untuk satu kunci, konflik saat order berbeda, dua kunci bersaing untuk satu order hanya menghasilkan satu sukses | Lulus |
| TestPaymentRollbackAndReplay | Gagal menulis outbox menyisakan nol pembayaran. Respons FAILED yang dianggap hilang diputar ulang identik bahkan sesudah kunci baru sukses. Satu gagal, satu sukses, dua event | Lulus |
| TestDeliveryOrderingAndRollback | Kegagalan satu order tidak menahan order lain. Rollback notifikasi menghapus tanda deduplikasi. Versi yang datang terlambat tidak mengubah status CANCELLED. Event arsip tidak muncul di sesi baru | Lulus |
| TestKafkaReplay | Publisher dihentikan sesudah ack sebelum penandaan. Reader ditutup setelah transaksi sebelum commit offset. Dua pengiriman terkonfirmasi dan tiga pembacaan menghasilkan satu notifikasi untuk event lama tanpa tarif. JSON rusak tersimpan sekali di karantina | Lulus |

### Pemadaman broker

```powershell
$env:API_PORT='18084'
docker compose -p ride-hailing-events up -d --build
powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/test-kafka.ps1
docker compose -p ride-hailing-events down
```

Lulus, exit 0. Sesi uji terisolasi, satu driver, seed 42 dan laju nol, tanpa OSRM. Skrip membuat order dan membatalkannya saat broker mati. Dua event bertahan di PostgreSQL. Sesudah broker hidup dan setelah restart worker, kedua notifikasi tetap unik. Keluaran berikut mencakup pengecekan order baru dan pembacaan ulang order terdahulu.

```text
pending=0 retries=0 notifications=2
offline pending=2 retries=1 oldest=0.520661
pending=0 retries=2 notifications=2
pending=0 retries=2 notifications=2
pending=0 retries=2 notifications=2
```

## Uji perjalanan dan browser

Dari terminal baru, ikuti [README](../../README.md) untuk menyiapkan dataset dan dependensi.

```powershell
docker compose --env-file data/osrm/active.env --profile routing up -d --build
powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/smoke.ps1
Set-Location frontend
npm.cmd ci --prefer-offline --no-audit --no-fund --cache ../data/npm-cache
npm.cmd run build
npm.cmd run check
npm.cmd run start -- --port 13000
# Dari terminal frontend kedua
npm.cmd run test:e2e -- --output=test-results/final
```

Smoke test lulus, exit 0. Monas ke Bundaran HI melalui OSRM sejauh 4.012 m dan 301 detik. Tarif terkunci Rp16.284, order melewati REQUESTED, MATCHED, PICKED_UP dan COMPLETED versi 4. Pembayaran SUCCEEDED sama dengan tarif tersebut. Replay menghasilkan ID yang sama. Riwayat berisi order.requested, order.matched, order.picked_up, order.completed dan payment.succeeded.

Build produksi dan pemeriksaan TypeScript lulus, exit 0. Pada `055f5ae` keempat tes Playwright lulus dalam 1,6 menit, exit 0. Dua lebar layar 1366 dan 390 piksel, pilihan jemput sebelum SSE terhubung, pembayaran dan lima notifikasi terurut. Uji terakhir menggunakan direktori sementara di drive D karena ruang drive C terbatas.

### Skenario pembayaran gagal dan lonjakan demand

Proyek `ride-hailing-events` dijalankan ulang dengan OSRM. File override lokal memasang salinan configs yang berisi `payment_scenario: fail_first` pada API. Sesi uji pemadaman diarsipkan melalui reset. Buat sesi 16 driver, laju nol, seed 42. Konfigurasi demo utama tetap success.

```powershell
$env:API_PORT='18084'
$root='data/test-fail-first'
New-Item -ItemType Directory -Force -Path $root | Out-Null
Copy-Item configs/*.yaml -Destination $root
(Get-Content configs/events.yaml).Replace('payment_scenario: success','payment_scenario: fail_first') | Set-Content "$root/events.yaml" -Encoding ascii
@'
services:
  api:
    volumes:
      - ./data/test-fail-first:/configs:ro
'@ | Set-Content "$root/override.yaml" -Encoding ascii
docker compose -f compose.yaml -f "$root/override.yaml" -p ride-hailing-events --env-file data/osrm/active.env --profile routing up -d --no-build
Set-Location frontend
$env:API_URL='http://127.0.0.1:18084'
npm.cmd run dev -- --webpack --port 13001
# Terminal frontend kedua
$env:LAB_URL='http://127.0.0.1:13001'
$env:LAB_FAIL_FIRST='1'
npm.cmd run test:e2e -- --grep "Trip receipt" --output=test-results/fail-first
# Reset sesi uji di dashboard 13001 agar READY
$env:LAB_SPIKE_TEST='1'
npm.cmd run test:e2e -- --grep "Demand spike" --output=test-results/spike
```

Uji retry lulus dalam 1,4 menit, exit 0. Satu order menghasilkan FAILED kemudian SUCCEEDED dengan nominal Rp16.284, satu kunci baru dari tombol Retry payment dan enam notifikasi terurut. SQL menunjukkan 12 event unik untuk ketiga pembatalan dari uji sebelumnya dan perjalanan ini.

Regresi lonjakan lulus dalam 1,3 menit, exit 0. Satu driver, 30 order tambahan, tarif terkunci tetap Rp16.284. Setelah kedaluwarsa, quote baru memakai 24.038 bps (2,4038×) dan tarif Rp39.143. Sesudah pengujian, layanan uji dihentikan dengan `docker compose -f compose.yaml -f data/test-fail-first/override.yaml -p ride-hailing-events --env-file data/osrm/active.env --profile routing down` tanpa menghapus volume.

## Kegagalan dan perbaikan

- Docker Desktop awalnya belum aktif. Setelah daemon tersedia, Kafka mengalami AccessDeniedException pada volume baru. Layanan kafka-init mengatur kepemilikan direktori volume untuk UID 1000. Startup berikutnya berhasil.
- PowerShell sempat salah membaca tanda koma pada tag dan karakter pipa pada filter. Perintah di atas memakai kutip untuk argumen gabungan. Migrasi 005 sempat mendeklarasikan ulang next_attempt_at dari 001. Deklarasi ganda dihapus. Saat startup database baru, migrate sempat gagal dengan SQLSTATE 57P03. Pemeriksaan kesiapan kini memakai TCP agar server sementara saat inisialisasi tidak dianggap siap.
- Publikasi pertama pernah gagal dengan Not Leader For Partition. Worker sekarang memastikan leader tersedia setelah CreateTopics. TestKafkaReplay lulus bersama seluruh regresi tanpa mengubah assertion.
- Smoke test pertama terputus sesudah PICKED_UP. Docker mencatat penghentian dan penghapusan container API dan worker saat itu. Setelah `docker compose --env-file data/osrm/active.env --profile routing up -d --no-build` perjalanan semula pulih ke COMPLETED dan pembayaran SUCCEEDED. Smoke test lengkap pada order baru lulus.
- Tiga tes browser awal lulus dalam 56,5 detik. Tes fail_first di server dev sempat timeout 180 detik saat menunggu quote dan kedua pilihan lokasi kosong. Snapshot awal memanggil clear. UI sekarang membedakan koneksi pertama dari pergantian sesi. Tes pembayaran menunggu Connected dan tes terpisah menahan SSE sampai setelah pemilihan lokasi.
- Verifikasi ulang sempat terhalang karena Next.js dan berkas @playwright/test hilang dari node_modules. Instalasi ulang dari lockfile pada drive D memulihkan 61 paket. Build dan tsc lulus kembali. Tidak ada perubahan lockfile.

## Batas hasil

AC-09 dan AC-10 diuji secara lokal. Satu broker, satu publisher, satu penerima simulasi per event. Tidak ada failover, transaksi uang nyata, SMS atau email. Retensi Kafka 24 jam. Backlog nol hanya membuktikan publisher sudah menerima ack. Uji notifikasi juga memeriksa efek consumer di PostgreSQL. Perbandingan strategi matching dan rangkaian chaos Tahap 5 menunggu persetujuan.
