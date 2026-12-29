# Rute Jakarta dan TravelTimeEstimator

[Matching](matching.md) · [Kontrak API](api-design.md) · [Simulator](simulator.md)

## Dua kebutuhan berbeda

| Operasi pada TravelTimeEstimator | Input | Output |
|---|---|---|
| Route | Asal dan tujuan | Jarak meter, durasi detik, geometri, estimator, is_estimate dan alasan fallback bila ada |
| PickupETAs | Daftar kandidat dan satu pickup | ETA tiap driver menuju pickup, sumber estimasi dan status keterjangkauan |

Gunakan objek `{lat, lon}` pada kontrak HTTP. Adapter OSRM dan GeoJSON menggunakan urutan longitude, latitude. Adapter Leaflet mengubahnya ke latitude, longitude bila menggunakan pasangan angka. Uji konversi dengan titik Jakarta yang nilai longitude-nya lebih dari 90.

**Garis lurus.** Hitung jarak Haversine dengan radius bumi dari konfigurasi, lalu bagi dengan kecepatan rata-rata positif dalam meter per detik. Geometri memuat dua titik. Tandai `estimator=straight_line` dan `is_estimate=true`. Angka tidak memperhitungkan belokan, sungai atau kemacetan.

**OSRM.** Gunakan profil mobil lokal. Route memberikan geometri GeoJSON lengkap, jarak dan durasi. Table memakai driver sebagai sources dan pickup sebagai destination. Arah ini penting pada jalan satu arah. Pertahankan pemetaan indeks kandidat ke ID. Gunakan durasi asli untuk pemeringkatan lalu bulatkan jarak dan waktu nonnegatif ke bilangan bulat terdekat, pecahan setengah ke atas, sebelum penetapan tarif. `estimator=osrm` dan `is_estimate=false` berarti hasil jaringan jalan, dengan durasi yang tetap berupa estimasi. Rujuk [OSRM HTTP API](https://project-osrm.org/docs/v5.24.0/api/) dan cocokkan dengan versi image terpilih saat implementasi.

## Saat OSRM bermasalah

| Kondisi | Keputusan |
|---|---|
| Koordinat salah atau di luar area | Tolak input sebelum routing |
| Timeout, koneksi putus, 5xx atau respons rusak | Pakai garis lurus untuk permintaan tersebut, catat fallback_reason dan metrik |
| Sebagian sel Table kosong | Lewati pasangan yang tak terjangkau dan pilih ETA OSRM valid terkecil |
| Semua pasangan kosong atau NoTable | Hitung ulang seluruh daftar valid dengan garis lurus dan tandai perkiraan |
| Route gagal menemukan jalan | Tampilkan dua titik dengan garis putus-putus dan keterangan bahwa jalan belum terverifikasi |

Hindari mengurutkan durasi OSRM bercampur waktu garis lurus pada satu pencarian. Jika satu bagian permintaan tabel gagal secara teknis, gunakan metode yang sama untuk seluruh daftar. Simpan metadata jemput terpisah dari metadata perjalanan. Quote yang sudah diterbitkan tidak dihitung ulang ketika OSRM pulih.

## Rencana script Tahap 2

1. Sediakan script PowerShell di `scripts/osrm/` yang menerima URL sumber, batas area, direktori kerja dan versi image. Gunakan ekstrak Java dari [Geofabrik Indonesia](https://download.geofabrik.de/asia/indonesia.html). Catat tanggal ekstrak serta checksum. Dukung pemakaian ulang PBF lokal.
2. Potong menggunakan [osmium extract](https://osmcode.org/osmium-tool/manual.html) dengan bounding box barat, selatan, timur, utara atau poligon. Tambahkan margin untuk jalan yang melintasi tepi. Usulan awal area demo daratan Jakarta adalah `106.68, -6.38, 106.98, -6.08`. Ini kotak simulasi dan bisa mencakup area tetangga. Validasi batas serta titik contoh sebelum memakainya.
3. Ikuti [alur MLD OSRM](https://github.com/Project-OSRM/osrm-backend) dengan satu versi image untuk `osrm-extract` memakai profil mobil, `osrm-partition`, `osrm-customize` dan `osrm-routed` dengan algoritma MLD. Pertahankan seluruh berkas pendamping hasil preprocessing.
4. Kerjakan di direktori sementara. Hentikan jika berkas rusak atau langkah gagal. Uji Route dua titik dan Table dua driver di Jakarta sebelum mengganti dataset lokal yang berfungsi.
5. Simpan data di `data/osrm/` di luar Git. Dokumentasikan sumber [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright), ruang disk aktual, waktu proses, versi dan perintah yang diuji.

Script ini dijadwalkan untuk Tahap 2. Tidak ada unduhan peta pada Tahap 0.
