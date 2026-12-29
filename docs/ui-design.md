# Dashboard peta Jakarta

[Alur pengguna](../PRD.md) · [Kontrak SSE](api-design.md) · [Kontrol simulasi](simulator.md)

## Prioritas layar

Peta menjadi area terbesar. Pengguna perlu melihat lokasi pilihan, perjalanan dan alasan tarif tanpa kehilangan konteks simulasi. Gunakan Next.js dengan TypeScript, Tailwind dan Leaflet di sisi browser. Data bisnis berasal dari API.

```text
Ride-Hailing Lab     Jakarta      Status sesi       Koneksi SSE
Driver tersedia     Menunggu     Dijemput     Dalam perjalanan
┌──────────────────┬─────────────────────────┬───────────────────┐
│ Simulasi         │                         │ Perjalanan        │
│ Driver           │    Peta Jakarta         │ Jemput dan tujuan │
│ Order per menit  │    Driver dan penumpang │ Jarak dan durasi  │
│ Seed             │    Rute dan zona surge  │ Rincian tarif     │
│ Mulai Jeda Reset │                         │ Sisa waktu quote  │
│ Lonjakan area    │    Legenda dan kredit   │ Pesan / Batalkan  │
└──────────────────┴─────────────────────────┴───────────────────┘
Riwayat status order terpilih dan notifikasi
```

Di layar sempit, pertahankan peta di atas panel bawah yang dapat dilipat. Pisahkan tab Kontrol dan Perjalanan. Sisakan ruang atribusi saat panel terbuka. Sediakan label input, navigasi keyboard, fokus terlihat, alternatif input koordinat dan teks status yang dapat dibaca tanpa membedakan warna.

## Interaksi pemesanan

1. Klik pertama memilih jemput dan klik kedua memilih tujuan. Pengguna dapat memilih ulang salah satu titik. Mengubah pilihan membatalkan pratinjau lama. Abaikan respons terlambat milik pasangan titik sebelumnya.
2. Tampilkan rute, jarak dan durasi perjalanan. Mulai Tahap 3 tampilkan dasar, komponen jarak, waktu, pengali, penyesuaian minimum, total rupiah serta sisa waktu quote dari jam server. Tandai estimasi garis lurus dengan garis putus-putus dan teks.
3. Aktifkan Pesan setelah pratinjau valid dan sesi berjalan. Cegah klik ganda saat menunggu. Setelah expiry, tawarkan harga baru untuk dikonfirmasi. Jangan mengirim order otomatis setelah perubahan harga.
4. Saat REQUESTED tampilkan waktu menunggu. Saat MATCHED sorot driver dan ETA jemput. Tampilkan Batalkan hanya di dua status itu. Saat PICKED_UP tampilkan sisa perjalanan. Setelah COMPLETED tampilkan ringkasan dan sejak Tahap 4 status pembayaran.
5. Mode Pilih area memanfaatkan klik berikutnya untuk memilih sel lonjakan. Minta laju tambahan dan durasi, tampilkan batas sel, lalu kembali ke mode perjalanan tanpa mengubah pickup.

## Lapisan peta

| Objek | Penanda | Detail |
|---|---|---|
| Driver bebas | Mobil hijau | Usia posisi, ID, status |
| Menuju jemput | Mobil biru | ID order dan ETA jemput |
| Mengantar | Mobil ungu | Tujuan dan status |
| Penumpang menunggu | Orang oranye | Waktu tunggu dan pickup |
| Tujuan | Bendera | Koordinat |
| Zona surge | Poligon transparan kuning hingga merah | Angka pengali, waktu sampel dan sel terpilih |

Perbarui marker berdasarkan ID. Interpolasi visual mengikuti geometri jalan bila tersedia. Sembunyikan posisi basi dari daftar tersedia. Saat SSE putus tampilkan waktu pembaruan terakhir dan hentikan animasi yang menebak posisi. Pulihkan dari snapshot baru. Bedakan peta kosong, data belum dimuat, tile gagal dan gangguan API.

## Peta dasar dan atribusi

Tampilkan tautan [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright) secara permanen di peta termasuk layar kecil. Gunakan `https://tile.openstreetmap.org/{z}/{x}/{y}.png` untuk demo interaktif ringan. Ikuti [kebijakan tile OSM](https://operations.osmfoundation.org/policies/tiles/) dengan cache browser normal dan Referer yang valid. Hindari prefetch massal, unduhan offline dan tes beban ke penyedia publik. Uji otomatis memakai tile lokal sintetis. Dataset routing OSRM diunduh secara terpisah.
