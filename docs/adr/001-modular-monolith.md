# ADR 001 — Satu Go module, dua proses

[Daftar keputusan](../architecture.md) · [Rancangan terkait](../architecture.md)

**Status** — Diterima sebagai rancangan Tahap 0. Verifikasi implementasi mengikuti [build plan](../../BUILDPLAN.md).

## Konteks

HTTP membutuhkan respons cepat. Matching, pergerakan dan retry perlu berjalan walau browser ditutup. Pemilik proyek perlu dapat menelusuri satu perubahan tanpa berpindah repository.

## Alternatif

Satu executable paling mudah dinyalakan tetapi pekerjaan latar ikut berhenti saat HTTP dimulai ulang. Microservices memberi jadwal rilis terpisah dengan tambahan kontrak dan operasi jaringan.

## Keputusan

Pisahkan entry point api dan worker dalam satu modul Go. Organisasikan logika menurut domain. Gunakan HTTP dari simulator agar beban melalui jalur yang sama dengan UI.

## Konsekuensi

Aturan transaksi dan model bisa dipakai bersama. Kedua proses perlu berkoordinasi saat migrasi dan berebut kapasitas koneksi database. Batasi pool tiap proses.

## Verifikasi dan kondisi peninjauan

Uji API tetap menerima order saat worker berhenti. Pertimbangkan pemisahan lebih jauh jika pengukuran menunjukkan satu domain perlu kapasitas atau pola rilis yang berbeda.
