# Arsitektur dan batas tanggung jawab

[Beranda](../README.md) · [Kontrak HTTP](api-design.md) · [Database](database.md)

Satu Go module melayani dua proses. Entry point menyusun dependency. Aturan bisnis berada di paket domain sehingga jalur HTTP dan pekerjaan latar dapat memanggil fungsi transaksi yang sama. Simulator berperan sebagai klien biasa saat melakukan aksi bisnis.

Diagram menunjukkan arsitektur target. Sampai Tahap 3, worker menjalankan matching, simulator dan pengumpulan sampel harga per sel. Event masih tersimpan di outbox PostgreSQL. Publisher, Kafka dan consumer dijadwalkan pada Tahap 4.

```mermaid
flowchart LR
  UI["Next.js dan Leaflet"] -->|HTTP| API["Go API"]
  API -->|SSE| UI
  UI -->|Tile| OSM["OpenStreetMap"]
  subgraph Worker["Go worker"]
    SIM["Simulator"]
    MATCH["Matching dan statistik"]
    PUB["Publisher outbox"]
    CON["Consumer"]
  end
  SIM -->|HTTP| API
  API --> PG[(PostgreSQL)]
  API --> R[(Redis)]
  API --> O["OSRM Jakarta"]
  MATCH --> PG
  MATCH --> R
  MATCH --> O
  PG -->|Outbox| PUB
  PUB --> K["Kafka KRaft"]
  K --> CON
  CON --> PG
```

## Jalur baca dan tulis

1. API memvalidasi input, memanggil layanan order dan menulis perubahan beserta event ke PostgreSQL. Respons dikirim setelah commit.
2. Worker mencari order REQUESTED secara berkala. Redis menyaring lokasi, PostgreSQL menentukan kelayakan bisnis dan OSRM memberi ETA. Transaksi singkat mengklaim satu pasangan.
3. Simulator mengambil status lewat HTTP, menghitung posisi berikutnya dan memanggil endpoint lokasi, pickup dan complete. Menutup tab tidak menghentikan worker.
4. API membaca snapshot PostgreSQL dan Redis secara berkala untuk dibagikan ke semua klien SSE dalam satu proses. Model awal memakai polling bersama agar alur lintas proses mudah diperiksa. Biaya baca bertambah seiring ukuran simulasi.
5. Sejak Tahap 4 publisher memindahkan event bisnis ke Kafka. Consumer menyimpan notifikasi. Matching dan dashboard tidak harus menunggu pengiriman Kafka.

## Target struktur monorepo

```text
AGENTS.md  BUILDPLAN.md  PRD.md  README.md
docs/                       desain, adr/, reports/
backend/
  cmd/api/                  HTTP dan streaming
  cmd/worker/               pekerjaan latar
  internal/
    driver/ order/ matching/ routing/
    pricing/ quote/ payment/ notification/
    simulator/ session/ httpapi/ outbox/ config/
    platform/               postgres/, redis/, kafka/, httpserver/
  migrations/               SQL berurutan
  tests/                    integration/, concurrency/, scenarios/, chaos/
frontend/src/               app/, components/, hooks/, lib/, types/
configs/                    app.yaml, matching.yaml, pricing.yaml, simulation.yaml
scripts/                    osrm/, seed/, benchmark/
infra/                      postgres/, kafka/, osrm/
data/osrm/                  hanya lokal
compose.yaml  .env.example  .gitignore  Makefile
```

File implementasi ditambahkan saat tahap terkait dimulai. Modul order memiliki aturan transisi dan operasi klaim. Matching menyusun prioritas dan memanggil operasi itu. Routing menerima koordinat tanpa mengetahui status order. Pricing menghitung komponen dari parameter dan statistik. Quote menyimpan hasil. Payment membaca tarif order. Hindari siklus impor dengan kontrak kecil di sisi pemakai.

## Batas kegagalan

| Gangguan | Respons yang diharapkan |
|---|---|
| PostgreSQL gagal | Hentikan perubahan bisnis, kembalikan 503, jangan mengakui keberhasilan tanpa commit |
| Redis gagal | Tunda matching, tandai lokasi dan surge tidak tersedia, tolak quote baru jika statistik tidak dapat dibaca. Quote tersimpan tetap dapat dipakai melalui PostgreSQL |
| OSRM gagal | Beralih ke garis lurus dengan metadata perkiraan |
| Kafka gagal | Outbox menumpuk, notifikasi terlambat, transaksi order tetap berlangsung |
| Worker berhenti | API masih menerima order, status menunggu tetap tersimpan, lanjutkan dari data persisten saat pulih |
| SSE terputus | UI menandai data lama lalu mengganti tampilan dari snapshot baru |

## Catatan keputusan

| ADR | Pertanyaan |
|---|---|
| [001](adr/001-modular-monolith.md) | Mengapa dua proses dalam satu modul? |
| [002](adr/002-postgresql-source-of-truth.md) | Siapa yang boleh menentukan penugasan? |
| [003](adr/003-redis-geo.md) | Bagaimana menemukan kandidat sekitar? |
| [004](adr/004-matching-concurrency.md) | Apa yang terjadi ketika dua transaksi memilih driver yang sama? |
| [005](adr/005-osrm-fallback.md) | Bagaimana menjaga transparansi saat rute gagal? |
| [006](adr/006-transactional-outbox.md) | Mengapa peristiwa bisnis perlu disimpan dahulu? |
| [007](adr/007-server-sent-events.md) | Bagaimana peta tetap mengikuti backend? |
