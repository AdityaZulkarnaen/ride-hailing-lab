# Harga, surge dan quote

[API](api-design.md) · [Skema](database.md) · [Tes](testing.md)

Harga memakai jarak dan durasi perjalanan penumpang dari pickup ke tujuan. ETA driver menuju pickup hanya dipakai dalam matching. Nilai berikut berasal dari [konfigurasi simulasi](../configs/pricing.yaml). Lihat [hasil uji Tahap 3](reports/tahap-3.md).

## Parameter di configs/pricing.yaml

| Parameter | Contoh | Arti |
|---|---:|---|
| base_idr | 5000 | Biaya dasar |
| per_km_idr | 2500 | Biaya per km |
| per_minute_idr | 250 | Biaya per menit |
| minimum_idr | 10000 | Tarif minimum setelah pengali |
| quote_ttl_seconds | 60 | Lama berlaku quote |
| cell_size_meters | 1000 | Sisi sel grid lokal |
| sample_seconds | 5 | Jarak waktu sampel |
| window_seconds | 60 | Panjang jendela berjalan |
| target_ratio | 1 | Rasio awal sebelum kenaikan |
| gain | 0.5 | Respons terhadap kelebihan rasio |
| alpha | 0.25 | Bobot sampel baru untuk EMA |
| max_surge_bps | 25000 | Batas 2,5 kali |
| spike_orders_per_minute | 60 | Laju tambahan maksimum dalam satu sel |
| spike_duration_seconds | 30 | Durasi maksimum lonjakan |

Asal grid dan batas area memakai konfigurasi wilayah simulasi yang sama. Validasi harga nonnegatif, TTL, ukuran sel dan interval positif, jendela minimal satu interval, gain nonnegatif, `0 < alpha ≤ 1` dan batas minimal 10000 bps. Satu kali tarif setara 10000 basis poin.

## Dari order menuju pengali

1. Proyeksikan koordinat ke meter relatif ke sudut barat daya memakai pendekatan lokal dengan lintang referensi tetap di tengah area. Hitung indeks x dan y dengan pembulatan ke bawah setelah dibagi sisi sel. Pakai batas bawah inklusif dan batas atas eksklusif. Backend mengirim poligon dan ID sel ke UI.
2. Tiap interval, hitung D dari order REQUESTED menurut sel pickup dan S dari driver online tanpa order aktif dengan lokasi segar menurut sel posisi. Satu ID hanya dihitung sekali per sampel. Simpan pasangan D dan S di Redis per sesi, sel dan waktu sampel. Dalam satu sampel valid, sel tanpa entitas bernilai nol secara implisit. Worker tunggal menulis seluruh jendela dan EMA dalam satu SET pada `run:{id}:pricing`. Redis menghapus key setelah dua interval tanpa pembaruan, termasuk saat jeda panjang. Setelah itu worker memulai jendela baru.
3. Pada jendela `(t − window, t]`, hitung rata-rata D dan rata-rata S dari sampel valid. Order yang terus menunggu berkontribusi selama ia menunggu. Rasio adalah `mean(D) / max(1, mean(S))`. Penyebut minimal satu membatasi efek supply nol.
4. Hitung `raw = clamp(1 + gain × max(0, ratio − target_ratio), 1, max_surge_bps / 10000)`. Haluskan dengan `next = alpha × raw + (1 − alpha) × previous`. Mulai dari 1. Terapkan sekali per sampel baru, terlepas dari banyaknya quote. Simpan presisi EMA sebelum pembulatan.
5. Bulatkan `next × 10000` ke basis poin terdekat dan batasi lagi. Setelah beban turun, sampel lama keluar dari jendela dan EMA berangsur menuju 1. Jika data hilang akibat Redis mati, tandai statistik tidak tersedia sampai sampel segar terkumpul. Jangan menganggap gangguan sebagai nol driver.

Contoh pengujian dengan rata-rata D = 8 dan S = 2 menghasilkan rasio 4, raw 2,5 dan EMA pertama 1,375 atau 13750 bps. Lonjakan dipicu dengan menghasilkan order melalui HTTP. Operator tidak bisa langsung menulis pengali.

[Implementasi](../backend/internal/pricing/window.go) membagi total D dengan nilai terbesar antara jumlah sampel dan total S. Hasilnya setara dengan rumus rata-rata di atas dan hanya memerlukan satu pembagian. Batas penyimpanan dan pengiriman ulang seluruh jendela cocok untuk skala demo. Untuk skala lebih besar, ukur ukuran payload Redis dan durasi tick.

## Perhitungan integer

Gunakan integer rupiah untuk setiap komponen. Untuk nilai nonnegatif, bulatkan masing-masing biaya ke rupiah terdekat, pecahan setengah ke atas. Periksa batas input serta overflow sebelum perkalian. Jangan memakai floating point untuk nominal.

```text
distance_idr = round_half_up(distance_meters × per_km_idr / 1000)
time_idr     = round_half_up(duration_seconds × per_minute_idr / 60)
subtotal_idr = base_idr + distance_idr + time_idr
surged_idr   = round_half_up(subtotal_idr × surge_bps / 10000)
total_idr    = max(minimum_idr, surged_idr)
```

| Komponen contoh | Perhitungan | Rupiah |
|---|---|---:|
| Dasar | Tetap | 5.000 |
| Jarak | 4.200 m × 2.500 / 1.000 | 10.500 |
| Durasi | 840 detik × 250 / 60 | 3.500 |
| Subtotal | Jumlah komponen | 19.000 |
| Tambahan surge | 15.000 bps atau 1,5 kali, dikurangi subtotal | 9.500 |
| Total | Maksimum dari 10.000 dan 28.500 | **28.500** |

Selisih `total_idr − surged_idr` ditampilkan sebagai penyesuaian minimum jika positif. Contoh lain, subtotal Rp6.000 dengan pengali 1,5 menghasilkan Rp9.000 sebelum minimum dan Rp10.000 setelah minimum.

## Mengunci dan memakai quote

`POST /quotes` memvalidasi titik, menghitung rute dan membaca pengali sel pickup. Simpan komponen, pengali, total, titik, sumber rute, waktu pembuatan dan expiry sebagai snapshot. Perubahan konfigurasi atau surge sesudahnya tidak mengubah snapshot.

`POST /orders` mengunci baris quote dari sesi aktif. Periksa pemakaian terdahulu lalu waktu aktual database setelah lock. Tepat pada expires_at quote sudah kedaluwarsa. Salin tarif serta titik ke order, insert order dengan quote_id unik dan tulis outbox dalam satu transaksi. Rollback memungkinkan percobaan ulang selama masih berlaku. Pembatalan tidak membebaskan quote.

Jika klien kehilangan respons setelah commit, tampilkan order yang sudah memakai quote. Hindari pemesanan otomatis dengan harga baru. Lihat [alur kegagalan API](api-design.md).
