# Rute Jakarta dan TravelTimeEstimator

[Matching](matching.md) · [Kontrak API](api-design.md) · [Simulator](simulator.md)

## Dua kebutuhan berbeda

| Operasi pada TravelTimeEstimator | Input | Output |
|---|---|---|
| Route | Asal dan tujuan | Jarak meter, durasi detik, geometri, estimator, is_estimate dan alasan fallback bila ada |
| PickupETAs | Daftar kandidat dan satu pickup | ETA tiap driver menuju pickup, sumber estimasi dan status keterjangkauan |

Gunakan objek `{lat, lon}` pada kontrak HTTP. Adapter OSRM dan GeoJSON menggunakan urutan longitude, latitude. Adapter Leaflet mengubahnya ke latitude, longitude bila menggunakan pasangan angka. Uji konversi dengan titik Jakarta yang nilai longitude-nya lebih dari 90.

**Garis lurus.** Hitung jarak Haversine dengan radius bumi dari konfigurasi, lalu bagi dengan kecepatan rata-rata positif dalam meter per detik. Geometri memuat dua titik. Tandai `estimator=straight_line` dan `is_estimate=true`. Angka tidak memperhitungkan belokan, sungai atau kemacetan.

**OSRM.** Gunakan profil mobil lokal. Route memberikan geometri GeoJSON lengkap, jarak dan durasi. Table memakai driver sebagai sources dan pickup sebagai destination. Arah ini penting pada jalan satu arah. Pertahankan pemetaan indeks kandidat ke ID. Gunakan durasi asli untuk pemeringkatan lalu bulatkan jarak dan waktu nonnegatif ke bilangan bulat terdekat, pecahan setengah ke atas, sebelum penetapan tarif. `estimator=osrm` dan `is_estimate=false` berarti hasil jaringan jalan, dengan durasi yang tetap berupa estimasi. Rujuk [OSRM HTTP API](https://project-osrm.org/docs/v5.24.0/api/) dan versi image yang tercatat dalam dataset.json.

## Saat OSRM bermasalah

| Kondisi | Keputusan |
|---|---|
| Koordinat salah atau di luar area | Tolak input sebelum routing |
| Timeout, koneksi putus, 5xx atau respons rusak | Pakai garis lurus untuk permintaan tersebut, sertakan fallback_reason pada rute |
| Sebagian sel Table kosong | Lewati pasangan yang tak terjangkau dan pilih ETA OSRM valid terkecil |
| Semua pasangan kosong atau NoTable | Hitung ulang seluruh daftar valid dengan garis lurus dan tandai perkiraan |
| Route gagal menemukan jalan | Tampilkan dua titik dengan garis putus-putus dan keterangan bahwa jalan belum terverifikasi |

Hindari mengurutkan durasi OSRM bercampur waktu garis lurus pada satu pencarian. Jika satu bagian permintaan tabel gagal secara teknis, gunakan metode yang sama untuk seluruh daftar. Simpan metadata jemput terpisah dari metadata perjalanan. Quote yang sudah diterbitkan tidak dihitung ulang ketika OSRM pulih.

## Persiapan Jakarta

Jalankan [prepare.ps1](../scripts/osrm/prepare.ps1) dari PowerShell. [Panduan lokal](local-development.md) menjelaskan cara mengaktifkan profil routing.

1. Ambil ekstrak Java dari [Geofabrik](https://download.geofabrik.de/asia/indonesia.html) ke `data/osrm/java.osm.pbf`. File yang ada dipakai kembali. Gunakan `-SourceFile` untuk memilih PBF lain. Unduhan memakai curl dengan resume dan nama sementara.
2. [Osmium](https://osmcode.org/osmium-tool/manual.html) memotong kotak `106.65,-6.41,106.99,-6.05` dengan strategi complete_ways. Area layanan `106.68,-6.38,106.98,-6.08` lebih kecil agar jalan dekat tepi dapat memutar. Kotak ini mencakup sebagian daerah tetangga.
3. OSRM v5.27.1 menjalankan extract dengan car.lua, partition dan customize untuk MLD dalam direktori versi terpisah. Server sementara memeriksa Route dan Table sebelum menulis `dataset.json` dan `active.env`. Direktori lama tetap ada. Script mencatat SHA256 untuk membandingkan input antarpercobaan.
4. Tanpa `OSRM_DATA`, Compose memilih StraightLine langsung. Dengan dataset aktif, timeout OSRM 1,5 detik memicu fallback per permintaan. Segmen simulasi yang sudah dimulai tetap menggunakan geometri awal sampai selesai.

Lihat [hasil pengukuran](reports/tahap-2.md). Data jalan dari [© OpenStreetMap contributors](https://www.openstreetmap.org/copyright). File lokal dan hasil preprocessing dikecualikan dari Git.
