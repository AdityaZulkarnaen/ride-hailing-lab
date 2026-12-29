# Siklus hidup order

[Database](database.md) · [Matching](matching.md) · [API](api-design.md)

```mermaid
stateDiagram-v2
    [*] --> REQUESTED
    REQUESTED --> MATCHED
    MATCHED --> PICKED_UP
    PICKED_UP --> COMPLETED
    REQUESTED --> CANCELLED
    MATCHED --> CANCELLED
    COMPLETED --> [*]
    CANCELLED --> [*]
```

## Satu perubahan per transaksi

| Dari | Aksi | Hasil | Dampak | Event |
|---|---|---|---|---|
| Belum ada | Pesan | REQUESTED | Simpan pickup dan tujuan, tanpa driver | order.requested |
| REQUESTED | Klaim | MATCHED | Simpan driver, ETA jemput dan sumber estimasi | order.matched |
| MATCHED | Jemput | PICKED_UP | Driver yang ditugaskan tetap terikat | order.picked_up |
| PICKED_UP | Selesai | COMPLETED | Lepas kapasitas driver, pertahankan riwayat | order.completed |
| REQUESTED | Batal | CANCELLED | Hapus dari permintaan menunggu | order.cancelled |
| MATCHED | Batal | CANCELLED | Lepas kapasitas driver, pertahankan riwayat | order.cancelled |

Selain pembuatan, ada lima transisi sah. Semua pasangan status lain, termasuk mengulang status yang sama, ditolak dengan HTTP 409. Setiap perubahan menyimpan waktu server, menaikkan versi satu kali dan menulis satu event dalam transaksi yang sama. Jika penulisan event gagal, rollback juga membatalkan perubahan status.

## Driver dan penumpang

Order terbuka untuk dashboard meliputi REQUESTED, MATCHED dan PICKED_UP. Hanya MATCHED dan PICKED_UP memegang kapasitas driver. Driver tersedia untuk order baru jika online, lokasinya segar, berada di sesi aktif dan tidak memegang kapasitas. Lokasi basi ketika mengantar tidak otomatis membatalkan order atau melepas driver.

Penumpang menunggu di pickup sampai PICKED_UP, kemudian bergerak bersama driver. Status pembayaran memiliki siklus terpisah. Payment gagal tidak mengembalikan order COMPLETED ke PICKED_UP.

## Balapan yang perlu dipahami

- **Batal bersamaan dengan jemput.** Keduanya mensyaratkan MATCHED. Perubahan pertama yang commit menang. Perubahan kedua ditolak karena status sudah berubah.
- **Batal bersamaan dengan matching.** Jika pembatalan menang, klaim REQUESTED gagal. Jika matching menang, pembatalan dari MATCHED masih sah hingga jemput. Dua event berurutan mungkin benar dalam kasus ini.
- **Dua worker mengklaim satu order.** Setelah row lock diperoleh, baca ulang status. Klaim hanya boleh mengubah satu baris REQUESTED. Nol baris berarti tidak ada event baru.
- **Dua order memilih satu driver.** Constraint PostgreSQL dan retry pada [algoritma matching](matching.md) menjaga kapasitas.

Reset simulator mengarsipkan sesi. Reset tidak menambah transisi ke diagram ini.
