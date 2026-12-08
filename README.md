# HP Mirror

Menampilkan layar HP Android di komputer Windows lewat Wi-Fi atau USB.

- `android/` : aplikasi HP (Java, MediaProjection + H.264), Android 5.0 ke atas
- `windows/` : aplikasi komputer (Go, tampilan di Edge/Chrome)

## Build

**GitHub Actions (opsional):** tambahkan dulu file `.github/workflows/build.yml`. Setelah itu setiap push menjalankan build. Unduh hasilnya di tab *Actions*, pilih run, bagian *Artifacts*.
APK dari tiap run ditandatangani dengan kunci baru, jadi hapus dulu versi lama di HP sebelum memasang.

**Manual (Ubuntu):**

    sudo apt install android-sdk-platform-23 aapt dalvik-exchange apksigner zipalign
    sh android/build.sh
    cd windows && go test ./... && GOOS=windows GOARCH=amd64 go build -o ../HPMirror.exe .

## Pemakaian

```text
PASANG
1. Komputer: simpan HPMirror.exe di satu folder, lalu jalankan. Jendela tampilan terbuka
   lewat Edge/Chrome. Biarkan jendela hitam (konsol) tetap terbuka.
   - Windows SmartScreen bisa memperingatkan karena file belum bertanda tangan penerbit.
   - Saat Windows Firewall bertanya, izinkan hanya untuk jaringan Private.
2. HP: salin HPMirror.apk, buka, lalu pasang (izinkan pemasangan dari sumber tersebut).
   Android bisa memberi peringatan karena aplikasi tidak dari Play Store.

SAMBUNG LEWAT WI-FI
1. HP dan PC di Wi-Fi yang sama.
2. Di HP pilih "Wi-Fi", isi alamat IP dan kode 6 angka dari layar PC, tekan Mulai.
3. Setujui izin merekam layar.

SAMBUNG LEWAT USB - cara A: USB tethering (paling mudah, tanpa unduhan tambahan)
1. Colok kabel, di HP aktifkan "Tethering USB" (menu Hotspot & tethering).
2. Alamat IP baru akan muncul di layar PC. Di HP pilih "Wi-Fi", isi IP itu dan kodenya.
   Catatan: selama tethering aktif, PC mungkin memakai kuota internet HP.

SAMBUNG LEWAT USB - cara B: USB debugging
1. Unduh "SDK Platform-Tools for Windows" dari
   https://developer.android.com/tools/releases/platform-tools
2. Ekstrak, taruh folder "platform-tools" di folder yang sama dengan HPMirror.exe.
3. Di HP aktifkan Opsi Pengembang > USB debugging, colok kabel, setujui permintaan di HP.
4. Tunggu status di PC "siap". Di HP pilih "Kabel USB", tekan Mulai.
   Matikan USB debugging lagi jika sudah tidak dipakai.

LAIN-LAIN
- Klik dua kali pada gambar untuk layar penuh.
- Belum ada: suara, kendali HP dari PC.
- Video lewat Wi-Fi tidak dienkripsi. Pakai di jaringan yang Anda percaya.
- Aplikasi yang melarang rekam layar (misalnya perbankan) akan tampil hitam.
```
