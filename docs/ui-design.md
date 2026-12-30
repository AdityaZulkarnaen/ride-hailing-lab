# Dashboard peta Jakarta

[Alur pengguna](../PRD.md) · [Kontrak SSE](api-design.md) · [Kontrol simulasi](simulator.md)

## Prioritas layar

[Keputusan produk](../PRODUCT.md) mengutamakan pemesanan. Di desktop, panel perjalanan mendampingi peta. Pada lebar 760 px atau kurang, peta berada di atas panel. Kontrol simulasi terbuka lewat tombol di header dan dapat ditutup dengan Escape. Manrope dipasang lokal. Warna aksi utama `#00684f` juga menandai titik jemput.

1. Pengguna memilih dua titik dengan klik, lokasi cepat atau input koordinat. Panel merangkum jarak dan durasi dari API. Garis putus-putus dan teks perkiraan menjelaskan fallback.
2. Tombol utama mengikuti keadaan sesi. Mulai atau lanjutkan simulasi untuk memesan. Saat menjalankan sesi baru, buka kontrol untuk memilih jumlah driver, laju dan seed. Reset meminta konfirmasi.
3. Mobil hijau tersedia, biru menjemput dan ungu mengantar. Ringkasan juga memakai label teks. Penumpang menunggu diberi ikon orang. Pada order terpilih, ikon ditempatkan di dalam pin jemput agar keduanya terlihat. Klik penumpang atau buka daftar order untuk mengikuti perjalanan.
4. SSE mengganti marker menurut ID dari snapshot terkini. Browser menandai koneksi terputus dan memblokir pemesanan sampai data segar diterima. Worker menghitung posisi di sepanjang jalan. Semua label, bantuan, status, pesan kesalahan dan nama aksesibilitas memakai bahasa Inggris. Nama jalan dari tile mengikuti OpenStreetMap.
5. Panel **Fare breakdown** menampilkan komponen IDR. Total dan sisa waktu tetap terlihat di atas **Book ride**. Ketika habis, klik **Refresh fare** lalu tinjau ulang harga.
6. Pilih jemput, buka **Simulation controls**, lalu tekan **Trigger demand spike**. Peta menampilkan sel berwarna kuning atau merah beserta pengali. Tarif quote yang sudah dikunci tetap sama.
7. Setelah perjalanan selesai, **Simulated payment** menampilkan hasil yang dibaca langsung dari API. Jika gagal, **Retry payment** mengirim upaya baru. **Trip updates** menampilkan notifikasi dalam waktu Jakarta dan dapat dibuka selama perjalanan. Riwayat bisa terlambat saat Kafka bermasalah. Membuka order lain atau memilih **New trip** menutup rincian sebelumnya.

## Peta dasar dan atribusi

Tampilkan tautan [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright) secara permanen di peta termasuk layar kecil. Gunakan `https://tile.openstreetmap.org/{z}/{x}/{y}.png` untuk demo interaktif ringan. Ikuti [kebijakan tile OSM](https://operations.osmfoundation.org/policies/tiles/) dengan cache browser normal dan Referer yang valid. Hindari prefetch massal, unduhan offline dan tes beban ke penyedia publik. Uji otomatis memakai tile lokal sintetis. Dataset routing OSRM diunduh secara terpisah.
