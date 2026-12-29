# Kontrak HTTP dan SSE

[Arsitektur](architecture.md) · [Status](state-machine.md) · [Harga](pricing.md) · [Event](events.md)

Endpoint Tahap 1 tersedia di `http://127.0.0.1:18080` pada konfigurasi bawaan. Endpoint tahap selanjutnya masih berupa rancangan. Semua contoh sintetis. JSON menggunakan snake_case, UUID untuk ID, waktu RFC 3339 UTC, meter, detik dan rupiah bulat. Lihat [contoh HTTP PowerShell](../scripts/smoke.ps1) untuk urutan lengkap.

## Konvensi

Koordinat berupa `{"lat":-6.1754,"lon":106.8272}`. Tolak nilai tak berhingga, titik di luar area dan pickup yang sama dengan tujuan. Sejak Tahap 2 baca `GET /simulation` untuk memperoleh run_id. Sertakan `X-Run-Id` pada penulisan terkait sesi, termasuk reset. Server menolak sesi lama dengan 409. Tahap 1 memakai satu sesi bawaan. Pembacaan dashboard memakai sesi aktif.

## Endpoint per tahap

| Tahap | Metode dan path | Input atau hasil utama |
|---|---|---|
| 1 | GET /health | 200 proses hidup. GET /ready memeriksa PostgreSQL dan Redis serta mengembalikan server_time dalam UTC |
| 1 | POST /drivers | display_name sintetis dan online → 201 dengan id |
| 1 | PATCH /drivers/{id} | online → 200. Offline mencegah matching baru |
| 1 | PUT /drivers/{id}/location | lat, lon, observed_at → 204. Tolak laporan lebih lama dari posisi tersimpan |
| 1 | GET /drivers | 200 daftar driver dengan pengamatan terakhir dan ketersediaan |
| 1 | POST /orders | 201 dengan id dan status REQUESTED. Body berubah pada Tahap 3 |
| 1 | GET /orders/{id} | 200 status, version, titik, driver dan estimasi jemput jika sudah ada |
| 1 | GET /orders?active=true | 200 order REQUESTED, MATCHED dan PICKED_UP |
| 1 | POST /orders/{id}/cancel | Body kosong atau reason opsional → 200 CANCELLED jika diizinkan. Tahap 1 hanya menyimpan status dan waktu pembatalan |
| 1 | POST /orders/{id}/pickup | driver_id yang cocok → 200 PICKED_UP |
| 1 | POST /orders/{id}/complete | driver_id yang cocok → 200 COMPLETED |
| 2 | POST /routes | pickup, destination → 200 rute dan metadata estimasi |
| 2 | GET /simulation | 200 run_id, state, konfigurasi efektif dan tick terakhir |
| 2 | POST /simulation/start | driver_count, orders_per_minute, seed dari READY. Body kosong saat melanjutkan PAUSED → 200 RUNNING |
| 2 | POST /simulation/pause | 200 setelah aksi tick yang berjalan selesai dan state PAUSED |
| 2 | POST /simulation/reset | 200 dengan run_id baru dan state READY |
| 2 | GET /snapshot | 200 kondisi dashboard lengkap |
| 2 | GET /events | 200 text/event-stream dengan snapshot dan pembaruan |
| 3 | POST /quotes | pickup, destination → 201 snapshot rute dan harga |
| 3 | GET /surge | 200 daftar cell_id, polygon, surge_bps, sampled_at |
| 3 | POST /simulation/spikes | cell_id, extra_orders_per_minute, duration_seconds → 202 jadwal lonjakan |
| 4 | POST /payments | Header Idempotency-Key dan order_id → 201 hasil upaya, replay mengembalikan status dan body semula |
| 4 | GET /orders/{id}/notifications | 200 daftar notifikasi untuk order tersebut |

Matching adalah operasi worker. Klien tidak boleh menentukan driver saat membuat order. Kontrol start, pause dan reset mengembalikan representasi simulasi terbaru. Gunakan 409 untuk kontrol yang tidak sesuai state.

## Perubahan kontrak pemesanan

Pada Tahap 1–2, `POST /orders` menerima objek berikut. Bentuk yang sama digunakan oleh `POST /routes` dan `POST /quotes` setelah tersedia.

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

Jika respons sukses hilang di jaringan, percobaan kedua mendapat 409 QUOTE_USED dengan order_id yang telah terbentuk. Klien mengambil order tersebut. Jika quote kedaluwarsa, minta penawaran baru dan tunggu konfirmasi harga.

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

## Kegagalan yang dapat ditangani

```json
{"error":{"code":"QUOTE_EXPIRED","message":"Penawaran telah berakhir. Minta harga baru."}}
```

| HTTP | Kode | Tindakan klien |
|---|---|---|
| 400 | INVALID_REQUEST, IDEMPOTENCY_KEY_REQUIRED | Perbaiki bentuk permintaan atau header |
| 404 | NOT_FOUND | Segarkan data terkait |
| 409 | INVALID_TRANSITION, RUN_CHANGED, LOCATION_OUTDATED | Ambil keadaan terbaru, jangan ulangi buta |
| 409 | QUOTE_USED, QUOTE_EXPIRED | Tampilkan order sebelumnya atau minta quote baru |
| 409 | IDEMPOTENCY_CONFLICT, ALREADY_PAID | Periksa input dan hasil yang tersimpan |
| 422 | OUTSIDE_AREA, INVALID_COORDINATES | Perbaiki pilihan titik |
| 503 | DEPENDENCY_UNAVAILABLE | Tampilkan gangguan dan coba ulang sesuai sifat operasi |

Pembayaran FAILED adalah hasil bisnis yang sudah tersimpan. Gangguan 503 dapat dicoba lagi dengan kunci sama. Lihat [aturan payment](events.md).

## Sinkronisasi dashboard

Saat `GET /events` tersambung, kirim event `snapshot` yang memuat run_id, seq, server_time, simulation, drivers, orders, metrics dan sejak Tahap 3 surge_cells. Kirim `update` dengan perubahan setelahnya, termasuk ID yang harus dihapus dari peta. Kirim heartbeat sebagai komentar SSE saat sepi. Setiap pesan data memiliki ID gabungan run_id dan seq.

Gunakan nomor urut dalam aliran aktif. Abaikan duplikat, dan ganti seluruh state lokal jika snapshot baru diterima. Saat nomor terlewat, koneksi ulang atau run_id berganti, mulai dengan snapshot penuh. Server dapat mengabaikan Last-Event-ID karena selalu mengirim kondisi terkini dahulu. Batasi antrean per klien dan putuskan koneksi lambat agar tidak menahan klien lain. Riwayat event penting dibaca dari penyimpanan bisnis.
