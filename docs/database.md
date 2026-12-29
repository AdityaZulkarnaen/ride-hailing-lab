# Model data dan batas transaksi

[Arsitektur](architecture.md) · [Status order](state-machine.md) · [Event](events.md)

[Migrasi pertama](../backend/migrations/001_core.sql) membuat runs, drivers, orders dan outbox. [Runner migrasi](../backend/migrations/migrate.go) memakai transaksi PostgreSQL, advisory lock dan tabel schema_migrations. File SQL bernomor dijalankan sekali sesuai urutan nama. Tambahkan file baru untuk perubahan berikutnya. Migrasi saat ini hanya mendukung arah maju. Nama kolom menggunakan snake_case. ID entitas memakai UUID, waktu memakai TIMESTAMPTZ UTC dan nilai rupiah kelak memakai BIGINT dengan batas nonnegatif. Koordinat divalidasi oleh API.

```mermaid
erDiagram
    RUNS ||--o{ DRIVERS : contains
    RUNS ||--o{ ORDERS : contains
    RUNS ||--o{ QUOTES : contains
    DRIVERS o|--o{ ORDERS : serves
    QUOTES o|--o| ORDERS : locks_price
    ORDERS ||--o{ PAYMENTS : has
    ORDERS ||--o{ NOTIFICATIONS : generates
    OUTBOX ||--o{ PROCESSED_EVENTS : consumed_by
```

Relasi quote opsional pada gambar mencakup riwayat Tahap 1–2. Relasi outbox ke consumer menggambarkan korelasi lewat event_id, tanpa foreign key lintas layanan.

## Tabel inti sejak Tahap 1

| Tabel | Kolom pokok | Aturan |
|---|---|---|
| runs | id, created_at, archived_at | Satu sesi awal tetap. Sejak Tahap 2 hanya satu sesi belum diarsipkan |
| drivers | id, run_id, online, created_at | Identitas unik lintas sesi. Lokasi terkini di Redis |
| orders | id, run_id, pickup_lat, pickup_lon, destination_lat, destination_lon, status, driver_id, version | FK driver dan sesi konsisten. Versi mulai 1 |
| orders · waktu | requested_at, matched_at, picked_up_at, completed_at, cancelled_at | Waktu aksi tersimpan saat transisi berhasil |
| orders · jemput | pickup_eta_seconds, pickup_estimator, pickup_is_estimate, location_observed_at | Simpan dasar keputusan agar hasil matching dapat diaudit |
| outbox | event_id, run_id, aggregate_type, aggregate_id, aggregate_version, event_type, schema_version, payload, occurred_at, published_at, attempts, next_attempt_at | event_id primary key, kombinasi tipe agregat, ID dan versi unik untuk satu event per perubahan |

Batasi status order ke lima nilai dalam [diagram](state-machine.md). REQUESTED wajib tanpa driver. MATCHED, PICKED_UP dan COMPLETED wajib memiliki driver. CANCELLED boleh menyimpan driver historis. Gunakan foreign key gabungan dengan run_id untuk mencegah asosiasi lintas sesi, serta unique key yang sesuai di tabel induk.

## Index penting

| Index | Kunci dan kondisi | Alasan |
|---|---|---|
| orders_one_active_per_driver | UNIQUE pada `driver_id` dengan predikat `status IN ('MATCHED', 'PICKED_UP')` | Menolak driver ganda di semua jalur tulis |
| orders_waiting | `(run_id, requested_at, id)` untuk REQUESTED | Urutan pencarian stabil |
| outbox_pending | `(next_attempt_at, occurred_at, event_id)` untuk published_at kosong | Mencari event yang siap dikirim |
| runs_current | UNIQUE pada ekspresi konstan untuk archived_at kosong | Maksimal satu sesi berjalan atau dijeda sejak Tahap 2 |

Partial unique index tetap berlaku saat dua proses membaca kandidat yang sama. Validasi aplikasi memberi pesan yang jelas, sedangkan database melindungi keadaan akhir. Lihat [dokumentasi PostgreSQL tentang partial index](https://www.postgresql.org/docs/current/indexes-partial.html).

## Perubahan bertahap

**Tahap 2.** [Migrasi 002](../backend/migrations/002_simulation.sql) mengarsipkan sesi awal dan menambahkan state, seed, driver_count, orders_per_minute, tick serta checkpoint JSONB pada runs. Checkpoint berisi progres armada dan jumlah order otomatis. Satu sesi READY baru dibuat tanpa menghapus order atau event historis.

**Tahap 3.** Tambahkan quotes dengan id, run_id, pickup, destination, distance_meters, duration_seconds, estimator, is_estimate, cell_id, surge_bps, fare_breakdown, total_idr, created_at dan expires_at. Simpan geometri atau referensi rute yang dipakai untuk pratinjau. Tambahkan quote_id unik, fare_idr dan sumber harga pada orders. FK memastikan quote berasal dari sesi yang sama.

Untuk data lama, tandai order sebelum migrasi sebagai `legacy`, pertahankan harga kosong dan arsipkan sesi awal sebelum demo baru. Setelah pengarsipan, tambahkan constraint `CHECK (quote_id IS NOT NULL AND fare_idr IS NOT NULL) NOT VALID` agar penulisan baru wajib memiliki quote dan tarif tanpa memvalidasi ulang baris lama. Larang perubahan bisnis pada sesi arsip. Jangan mengarang nilai tarif lama. Uji migrasi dari dataset Tahap 2 dan dari kondisi kosong.

Perhatikan bahwa [aturan NOT VALID pada PostgreSQL](https://www.postgresql.org/docs/17/sql-altertable.html) tetap memeriksa update terhadap baris lama. Karena itu, selesaikan penandaan data lama sebelum memasang constraint tersebut.

**Tahap 4.** Tambahkan processed_events dengan primary key `(consumer_name, event_id)`, notifications dengan kunci unik `(event_id, recipient_id)`, dan payments dengan id, run_id, order_id, amount_idr, status, idempotency_key unik, request_fingerprint, response_status, response_body, created_at. Batasi satu SUCCEEDED per order dengan partial unique index. Upaya FAILED tetap tercatat.

## Transaksi yang tidak boleh dipisah

| Operasi | Perubahan atomik di PostgreSQL |
|---|---|
| Pemesanan | Validasi sesi dan quote bila berlaku, insert order dan event order.requested. Keberadaan order menentukan quote sudah dipakai |
| Matching atau transisi | Periksa status dan syarat tindakan, ubah order dan versinya, insert event |
| Pembayaran | Periksa order, simpan kunci, hasil dan event pembayaran |
| Consumer | Catat pemrosesan event bersama efek lokal seperti notifikasi |

Gunakan transaksi singkat READ COMMITTED dengan row lock dan kondisi pada perubahan. Matching mengunci order lalu driver. Saat INSERT atau UPDATE order dan driver, trigger guard_run memeriksa state dan mengambil FOR SHARE pada sesi aktif. Pause dan reset meminta FOR UPDATE pada sesi, tanpa mengunci ulang order atau driver. Sejak Tahap 3, konsumsi quote akan mengunci quote sebelum membuat order. Jangan membuka transaksi ketika menunggu OSRM atau Kafka.

## Data sementara di Redis

Gunakan awalan `run:{id}`. Simpan indeks GEO posisi, metadata posisi per driver dengan waktu observasi, dan sampel demand/supply per sel. Tulis koordinat dan metadata dalam satu operasi atomik yang menolak update lebih lama. Indeks GEO bisa tetap memuat ID yang metadata waktunya telah hilang. Selalu saring hasilnya. Bangun ulang data dari heartbeat driver dan pembacaan order setelah Redis pulih.
