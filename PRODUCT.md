# Ride-Hailing Lab

<!-- impeccable:product-schema 1 -->

## Platform

web

## Stack

Next.js, TypeScript, Tailwind, Leaflet, tile OpenStreetMap dan SSE. Backend Go mengelola simulasi Jakarta.

## Users

Pengguna demo memilih jemput dan tujuan lalu memantau perjalanan. Pemilik portofolio memperlihatkan cara kerja sistem, mengubah beban dan memeriksa perilaku transaksi.

## Product Purpose

Pemesanan menjadi fokus layar. Kontrol simulasi dibuka saat dibutuhkan. Pengguna dapat melihat hubungan antara rute, ketersediaan driver dan status order.

## Capabilities and Constraints

Simulator memakai HTTP API yang sama dengan UI. Data sintetis saja. Tampilkan atribusi OpenStreetMap, status koneksi, dan tanda perkiraan saat OSRM gagal. Gunakan bahasa Inggris untuk UI. Rincian harga dan waktu kedaluwarsa berasal dari quote. Pembayaran mengikuti tahapan [PRD](PRD.md).

## Evidence on Hand

Gunakan [laporan pengujian](docs/reports/README.md) dan data sesi aktif. Jangan menampilkan metrik atau tarif fiktif sebagai hasil pengukuran.
