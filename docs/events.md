# Outbox, Kafka, notifikasi dan pembayaran

[Database](database.md) · [Status order](state-machine.md) · [ADR 006](adr/006-transactional-outbox.md)

## Dari transaksi ke notifikasi

```mermaid
sequenceDiagram
    participant S as Layanan domain
    participant P as PostgreSQL
    participant W as Publisher
    participant K as Kafka
    participant C as Consumer
    S->>P: Perubahan bisnis dan outbox dalam satu transaksi
    P-->>S: Commit
    W->>P: Baca event belum terbit
    W->>K: Publish dengan event_id tetap
    K-->>W: Acknowledgement
    W->>P: Tandai published_at
    K->>C: Kirim event
    C->>P: Catat event dan notifikasi secara atomik
    P-->>C: Commit
    C->>K: Commit offset
```

Tahap 1 menyimpan event order. Tahap 4 mengaktifkan publisher dan consumer di worker dengan Kafka mode KRaft. Lokasi sementara dan snapshot SSE disampaikan sebagai data tampilan. Event bisnis yang didistribusikan selalu berawal dari outbox.

## Kontrak event versi 1

```json
{
  "event_id": "d89307e3-665b-4450-84c3-474a5a23e630",
  "run_id": "fb4b2b18-9548-4f17-b2b4-db21e2af70bc",
  "aggregate_type": "order",
  "aggregate_id": "a0316243-7fa3-471d-ab20-5bdafb50c834",
  "aggregate_version": 2,
  "event_type": "order.matched",
  "schema_version": 1,
  "occurred_at": "2026-12-29T07:32:08Z",
  "payload": {"driver_id":"858688d6-079f-4e87-813b-076be91bba03","pickup_eta_seconds":180}
}
```

| Topik | Jenis | Kunci partisi |
|---|---|---|
| ride.orders.v1 | order.requested, order.matched, order.picked_up, order.completed, order.cancelled | ID order |
| ride.payments.v1 | payment.succeeded, payment.failed | ID order, juga disertakan dalam payload bersama nominal dan ID pembayaran |

ID dan versi agregat pembayaran merujuk ke upaya payment. Jenis dan schema_version menentukan cara membaca payload. Tambahkan field opsional untuk evolusi kompatibel. Siapkan reader dan pengujian replay sebelum beralih ke versi yang memutus kompatibilitas. Event lama yang tidak memiliki tarif tetap bisa diproses.

## Pengiriman minimal sekali

[Konfigurasi](../configs/events.yaml) memakai satu broker KRaft lokal, satu partisi per topik dan satu replika. Worker menunggu leader sebelum menerbitkan pesan. Retensi log Kafka di Compose adalah 24 jam. Publisher membaca maksimal 25 agregat tiap putaran, menunggu 500 ms di antara putaran dan membatasi waktu kirim per pesan hingga 4 detik. Setelah kegagalan, jeda per event berlipat dari 500 ms sampai 15 detik. PostgreSQL tidak menahan lock selama I/O Kafka.

Consumer `ride-notifications-v1` memproses satu pesan setiap kali. Untuk pesan dengan format, topik atau kunci tidak valid, worker mengulang pemeriksaan dua kali lalu menyimpan byte asli di `quarantined_events`. Kegagalan database atau commit offset membuat consumer menunggu dan mengulang langkah yang sama. Gangguan consumer yang melebihi retensi Kafka berisiko kehilangan notifikasi dan membutuhkan replay dari outbox tersimpan.

- Mulai dengan satu publisher. Baca per kelompok kecil. Dahulukan versi terendah yang belum terkirim untuk tiap agregat. Kegagalan satu order tidak boleh memblokir order lain.
- Tandai published_at hanya setelah broker mengakui. Jika proses mati setelah publish, event yang sama bisa terkirim lagi dengan ID semula. Gunakan backoff terbatas dan ukur usia event tertua, jumlah tertunda serta retry.
- Consumer memasukkan pasangan consumer_name dan event_id dengan penanganan konflik. Jika baru, tulis notifikasi di transaksi yang sama. Jika duplikat, lewati efek. Commit offset setelah transaksi berhasil. Hindari melompati offset yang belum selesai.
- Pisahkan kesalahan sementara dari payload rusak. Setelah batas retry, karantina payload gagal beserta alasan, sumber dan identitas secara persisten sebelum memajukan offset. Replay memakai event_id semula. Tandai versi yang terlewat agar proyeksi status tidak mundur.
- Notifikasi disimpan untuk dashboard sesuai run_id. Replay event sesi lama tidak mengubah sesi aktif. Tidak ada email, SMS atau penagihan eksternal.

## Payment simulasi

Setelah COMPLETED, simulator meminta pembayaran lewat `POST /payments` dengan `Idempotency-Key` stabil untuk satu upaya, misalnya turunan ID order dan nomor upaya. Nominal diambil dari fare_idr yang terkunci. Jangan mengirim data kartu. Hasil simulasi diatur lewat konfigurasi skenario.

1. Validasi kunci dan bentuk request. Bentuk fingerprint dari operasi, run_id dan order_id yang sudah dinormalisasi. Cek kunci tersimpan lebih awal agar replay memperoleh respons asli.
2. Di dalam transaksi kunci order, periksa ulang kunci, status dan harga. Hanya order COMPLETED bertarif yang dapat dibayar. Tolak upaya baru jika sebelumnya sudah sukses.
3. Simpan kunci unik, fingerprint, hasil SUCCEEDED atau FAILED, status serta body HTTP dan satu event. Jika insert kunci bertabrakan, rollback dan baca hasil pemenang. Kunci sama dengan fingerprint berbeda menghasilkan 409.
4. Balas setelah commit. Retry dengan kunci sama termasuk hasil FAILED mengembalikan hasil awal. Upaya baru sesudah FAILED memakai kunci baru. Gangguan sebelum commit tidak menyimpan hasil palsu. Index unik untuk sukses per order melindungi dari dua kunci berbeda.

Pembayaran hanya dijalankan melalui endpoint. Consumer order.completed menangani notifikasi, sehingga replay event tidak memulai penagihan kedua.

## Pemulihan pembayaran

Setiap tick aktif, simulator mengambil `GET /payments/pending` dan memakai `sim:<order_id>:1`. Hanya penyelesaian baru setelah migrasi 004 yang masuk antrean. Jika worker berhenti di antara penyelesaian dan pembayaran, tick berikutnya pada sesi tersebut melanjutkannya. Reset mengarsipkan sesi dan menghentikan upaya otomatis untuk sesi itu.

`success` selalu berhasil, `fail_first` menggagalkan upaya pertama per order, sedangkan `fail` selalu gagal. Setelah FAILED, tombol **Retry payment** mengirim `retry:<payment_id_yang_gagal>`. Dua tab yang memulai ulang dari hasil yang sama memakai kunci yang sama.
