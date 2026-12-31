# Laporan tahap dan eksperimen

[Kembali ke pengujian](../testing.md) · [Build plan](../../BUILDPLAN.md)

- [Tahap 0 · Pemeriksaan dokumentasi](tahap-0.md)
- [Tahap 1 · Core order dan matching](tahap-1.md)
- [Tahap 2 · Rute Jakarta, simulator dan dashboard](tahap-2.md)
- [Tahap 3 · Harga, quote dan lonjakan demand](tahap-3.md)
- [Tahap 4 · Kafka, notifikasi dan pembayaran](tahap-4.md)
- [Perbaikan pergerakan driver saat zoom](gerak-driver.md)
- [Tahap 5 · Perbandingan matching dan pemulihan layanan](tahap-5.md)

Gunakan satu laporan Markdown untuk setiap tahap implementasi. Bedakan hasil observasi dan perkiraan. Tautkan data mentah tanpa rahasia, termasuk keluaran gagal.

## Format laporan

1. Sebutkan tahap, tanggal, revisi bila tersedia, tujuan dan ID kriteria dari PRD.
2. Ringkas perubahan, keputusan, konsekuensi dan cara menjalankan dari kondisi bersih.
3. Catat OS, CPU, RAM, versi runtime dan image, konfigurasi efektif, seed serta data peta yang relevan.
4. Untuk setiap tes, tulis perintah persis, data awal, hasil yang diharapkan, hasil aktual, exit code dan status. Gunakan lulus, gagal, terhalang atau belum dijalankan.
5. Lampirkan bukti untuk assertion utama, termasuk jumlah baris, error dan output pengujian. Jika diperbaiki, catat penyebab serta hasil uji ulang.
6. Tutup dengan kriteria yang belum terpenuhi, risiko tersisa dan batas tahap berikutnya.

## Tabel perbandingan Tahap 5

Isi satu baris per skenario, strategi dan pengulangan. Simpan data rinci terpisah bila tabel terlalu lebar.

| Skenario | Seed | Strategi | Ulangan | Jumlah order | Match rate | P95 matching (ms) | ETA jemput (s) | Penugasan ganda |
|---|---|---|---|---|---|---|---|---|

Tambahkan waktu tunggu, utilisasi, throughput, error, fallback dan pemulihan mengikuti [definisi metrik](../testing.md). Jelaskan penyimpangan, variasi antarulangan dan ancaman terhadap validitas. Tabel kosong tidak berarti nilai metrik nol.
