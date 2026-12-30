# Kontrak HTTP dan SSE

[Arsitektur](architecture.md) · [Status](state-machine.md) · [Harga](pricing.md) · [Event](events.md)

Endpoint Tahap 1 sampai 4 tersedia di `http://127.0.0.1:18080` pada konfigurasi bawaan. Endpoint tahap selanjutnya masih berupa rancangan. Semua contoh sintetis. JSON menggunakan snake_case, UUID untuk ID, waktu RFC 3339 UTC, meter, detik dan rupiah bulat. Lihat [contoh HTTP PowerShell](../scripts/smoke.ps1) untuk urutan lengkap.

## Konvensi

Koordinat berupa `{"lat":-6.1754,"lon":106.8272}`. Tolak nilai tak berhingga, titik di luar area dan pickup yang sama dengan tujuan. Sejak Tahap 2 baca `GET /simulation` untuk memperoleh run_id. Sertakan `X-Run-Id` pada penulisan terkait sesi, termasuk reset. Server menolak sesi lama dengan 409. Header tidak diperlukan untuk `POST /routes` yang hanya membaca. Saat READY atau PAUSED, hanya kontrol, pembayaran order yang sudah selesai dan pembatalan sah yang boleh mengubah data. Pembacaan dashboard memakai sesi aktif.

## Endpoint per tahap

| Tahap | Metode dan path | Input atau hasil utama |
|---|---|---|
| 1 | GET /health | 200 proses hidup. GET /ready memeriksa PostgreSQL dan Redis serta mengembalikan server_time dalam UTC |
| 1 | POST /drivers | display_name sintetis dan online → 201 dengan id |
| 1 | PATCH /drivers/{id} | online → 200. Offline mencegah matching baru |
| 1 | PUT /drivers/{id}/location | lat, lon, observed_at → 204. Tolak laporan lebih lama dari posisi tersimpan |
| 1 | GET /drivers | 200 daftar driver dengan pengamatan terakhir dan ketersediaan |
| 1 | POST /orders | 201 dengan id dan status REQUESTED. Wajib quote_id sejak Tahap 3 |
| 1 | GET /orders/{id} | 200 status, version, titik, driver dan estimasi jemput jika sudah ada |
| 1 | GET /orders?active=true | 200 order REQUESTED, MATCHED dan PICKED_UP |
| 1 | POST /orders/{id}/cancel | Body kosong atau reason opsional → 200 CANCELLED jika diizinkan. Tahap 1 hanya menyimpan status dan waktu pembatalan |
| 1 | POST /orders/{id}/pickup | driver_id yang cocok → 200 PICKED_UP |
| 1 | POST /orders/{id}/complete | driver_id yang cocok → 200 COMPLETED |
| 2 | POST /routes | pickup, destination → 200 rute dan metadata estimasi |
| 2 | GET /simulation | 200 run_id, state, konfigurasi efektif dan tick terakhir |
| 2 | POST /simulation/start | driver_count, orders_per_minute, seed dari READY. Body kosong saat melanjutkan PAUSED → 200 RUNNING |
| 2 | POST /simulation/pause | 200 PAUSED setelah aksi HTTP yang sedang diproses selesai |
| 2 | POST /simulation/reset | 200 dengan run_id baru dan state READY |
| 2 | GET /snapshot | 200 kondisi dashboard lengkap |
| 2 | GET /events | 200 text/event-stream dengan snapshot dan pembaruan |
| 3 | POST /quotes | pickup, destination → 201 snapshot rute dan harga |
| 3 | GET /surge | 200 daftar cell_id, polygon, surge_bps, sampled_at |
| 3 | POST /simulation/spikes | cell_id, extra_orders_per_minute, duration_seconds → 202 jadwal lonjakan |
| 4 | POST /payments | Header Idempotency-Key dan order_id → 201 hasil upaya, replay mengembalikan status dan body semula |
| 4 | GET /payments/pending | 200 array ID order yang menunggu upaya otomatis dalam sesi aktif, maksimal batch_size |
| 4 | GET /orders/{id}/payment | 200 upaya terbaru atau `null` jika belum ada |
| 4 | GET /events/status | 200 statistik outbox dan karantina lintas sesi |
| 4 | GET /orders/{id}/notifications | 200 daftar notifikasi untuk order tersebut |

Matching adalah operasi worker. Klien tidak boleh menentukan driver saat membuat order. Kontrol start, pause dan reset mengembalikan representasi simulasi terbaru. Gunakan 409 untuk kontrol yang tidak sesuai state.

## Perubahan kontrak pemesanan

Gunakan isi berikut untuk `POST /routes` dan `POST /quotes`. Order sejak Tahap 3 hanya menerima quote_id.

```json
{
  "pickup": {"lat": -6.1754, "lon": 106.8272},
  "destination": {"lat": -6.1950, "lon": 106.8230}
}
```

Mulai Tahap 3, UI memakai hasil `POST /quotes` untuk menampilkan rute dan rincian tarif. Berikut contoh respons yang dipersingkat dengan geometri dihilangkan. Angka digunakan untuk memeriksa perhitungan dan tidak berasal dari pengukuran OSRM.

```json
{
  "quote_id": "66753a91-85c8-4da7-a799-23d85aabd11e",
  "created_at": "2026-12-29T07:30:00Z",
  "expires_at": "2026-12-29T07:31:00Z",
  "route": {
    "distance_meters": 4200,
    "duration_seconds": 840,
    "estimator": "osrm",
    "is_estimate": false
  },
  "fare": {
    "currency": "IDR",
    "base_idr": 5000,
    "distance_idr": 10500,
    "time_idr": 3500,
    "subtotal_idr": 19000,
    "surge_bps": 15000,
    "surge_extra_idr": 9500,
    "minimum_adjustment_idr": 0,
    "total_idr": 28500
  }
}
```

Mulai saat itu `POST /orders` hanya menerima body berikut. Tolak koordinat, driver, tarif dan field tambahan dari klien. Permintaan tanpa quote_id tidak lagi diterima.

```json
{"quote_id":"66753a91-85c8-4da7-a799-23d85aabd11e"}
```

Jika respons sukses hilang di jaringan, percobaan kedua mendapat 409 QUOTE_USED dengan error.order_id yang telah terbentuk. Klien mengambil order tersebut. Jika quote kedaluwarsa, minta penawaran baru dan tunggu konfirmasi harga.

Saat routing gagal, objek route menyertakan alasan dan garis dua titik. Order dengan ETA jemput fallback menyertakan `pickup_estimator` dan `pickup_is_estimate` secara terpisah.

```json
{
  "distance_meters": 2228,
  "duration_seconds": 279,
  "estimator": "straight_line",
  "is_estimate": true,
  "fallback_reason": "osrm_timeout",
  "geometry": {"type":"LineString","coordinates":[[106.8272,-6.1754],[106.8230,-6.1950]]}
}
```

## Pembayaran dan notifikasi

Kirim `POST /payments` dengan `X-Run-Id`, satu `Idempotency-Key` berisi 1–200 byte setelah spasi tepi dihapus dan body `{"order_id":"a0316243-7fa3-471d-ab20-5bdafb50c834"}`. API mengambil nominal dari order. Contoh respons HTTP 201 untuk upaya tersimpan berikut juga merupakan bentuk data GET pembayaran terakhir.

```json
{"payment_id":"f45229ee-142a-4eb7-a6a0-f6e4b1830ae7","order_id":"a0316243-7fa3-471d-ab20-5bdafb50c834","amount_idr":16284,"status":"SUCCEEDED","created_at":"2026-12-30T15:39:30Z"}
```

`GET /orders/{id}/notifications` mengembalikan array berurutan menurut waktu kejadian. Setiap elemen memiliki `event_id`, `event_type`, `occurred_at` dan `version_gap`. Nilai true menandakan versi sebelumnya belum tercatat saat pesan diterima. Riwayat bisa terlambat dibanding hasil pembayaran. Order dari sesi lama menghasilkan 404.

`GET /events/status` memuat `pending`, `oldest_seconds`, `retries` kumulatif untuk pengiriman outbox dan `quarantined`. Pending nol masih memungkinkan consumer tertinggal.

## Kegagalan yang dapat ditangani

```json
{"error":{"code":"QUOTE_EXPIRED","message":"Penawaran telah berakhir. Minta harga baru."}}
```

| HTTP | Kode | Tindakan klien |
|---|---|---|
| 400 | INVALID_REQUEST, IDEMPOTENCY_KEY_REQUIRED | Perbaiki bentuk permintaan atau header |
| 404 | NOT_FOUND | Segarkan data terkait |
| 409 | INVALID_TRANSITION, RUN_CHANGED, NOT_RUNNING, LOCATION_OUTDATED | Ambil keadaan terbaru, jangan ulangi buta |
| 409 | QUOTE_USED, QUOTE_EXPIRED | Tampilkan order sebelumnya atau minta quote baru |
| 409 | IDEMPOTENCY_CONFLICT, ALREADY_PAID, NOT_PAYABLE | Periksa input dan hasil yang tersimpan |
| 422 | OUTSIDE_AREA, INVALID_COORDINATES | Perbaiki pilihan titik |
| 409 | SPIKE_ACTIVE | Tunggu lonjakan sebelumnya selesai |
| 503 | SURGE_UNAVAILABLE | Tunggu pricing_ready sebelum meminta quote baru |
| 503 | DEPENDENCY_UNAVAILABLE | Tampilkan gangguan dan coba ulang sesuai sifat operasi |

Pembayaran FAILED adalah hasil bisnis yang sudah tersimpan. Gangguan 503 dapat dicoba lagi dengan kunci sama. Lihat [aturan payment](events.md).

## Lonjakan dan zona

`GET /surge` mengembalikan daftar sel yang dilacak, termasuk pengali, waktu sampel dan empat sudut polygon berbentuk objek lat/lon. `GET /surge?lat=-6.1754&lon=106.8272` mengembalikan daftar berisi satu sel untuk titik itu, termasuk saat tarif normal. Ambil cell_id hasilnya untuk `POST /simulation/spikes` dengan X-Run-Id pada sesi RUNNING.

```json
{"cell_id":"16:22","extra_orders_per_minute":60,"duration_seconds":30}
```

Respons 202 menyertakan start_tick dan end_tick eksklusif. Satu sesi dapat memiliki satu lonjakan aktif sekaligus. Gunakan nilai positif dalam batas konfigurasi yang menghasilkan setidaknya satu order.

## Sinkronisasi dashboard

Sejak Tahap 4, `notification_count` menghitung notifikasi di sesi aktif. Jika jumlah berubah, UI meminta ulang riwayat order yang sedang dibuka.

Sejak Tahap 3, snapshot juga memuat `pricing_ready`, `surge_cells` untuk sel di atas 1×, `spike_orders_per_minute` dan `spike_duration_seconds`. Objek simulation dapat menyertakan jadwal spike. Pemesanan memakai harga dari respons quote, bukan pengali terbaru di snapshot.

`GET /events` mengirim `snapshot` saat tersambung, saat run_id berubah, atau jika nomor urut terlewat. Event `update` juga berisi keadaan lengkap. Klien mengganti daftar driver dan order aktif sehingga marker yang tidak ada lagi otomatis hilang. Gunakan `GET /snapshot` untuk memeriksa bentuk data yang sama tanpa membuka stream.

Setiap pesan memakai ID `run_id/seq` dan memuat `run_id`, `seq`, `server_time`, `simulation`, `drivers` dan `orders`. Nomor urut berlaku di proses API saat ini. Snapshot pertama menggantikan data lama meski server baru saja restart. Server tidak memutar ulang riwayat Last-Event-ID.

API berbagi satu hasil baca per interval (bawaan 1 detik) antarbrowser. Frame berkala berfungsi sebagai penanda koneksi hidup. Setiap penulisan memiliki tenggat. Browser mencoba menyambung ulang setelah 6,5 detik tanpa frame. [ADR 007](adr/007-server-sent-events.md) menjelaskan kompromi biaya jaringan.
