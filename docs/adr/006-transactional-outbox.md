# ADR 006 — Transactional outbox dan consumer idempotent

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../events.md)

**Status** — Diterima sebagai rancangan Tahap 0. Verifikasi implementasi mengikuti [build plan](../../BUILDPLAN.md).

## Konteks

Proses dapat mati setelah order disimpan namun sebelum Kafka mengakui pengiriman. Proses juga bisa mati setelah menerima acknowledgement dan sebelum mencatatnya.

## Alternatif

Publish sebelum commit bisa menyebarkan order yang akhirnya gagal. Publish langsung setelah commit memiliki celah kehilangan event. CDC dapat dipertimbangkan dengan tambahan infrastruktur.

## Keputusan

Simpan event dalam transaksi domain sejak Tahap 1. Sejak Tahap 4 kirim ke Kafka dengan ID stabil dan gunakan kunci unik per consumer dan event ketika menyimpan efek lokal.

## Konsekuensi

Ada latensi polling, kebutuhan retensi dan kemungkinan duplikasi transport. Efek lokal aman untuk replay selama catatan deduplikasi masih tersedia. Retensi deduplikasi harus mencakup rentang replay.

## Verifikasi dan kondisi peninjauan

Matikan publisher dan consumer di kedua sisi acknowledgement. Tinjau CDC atau pembagian publisher jika backlog terus bertambah ketika broker sehat.
