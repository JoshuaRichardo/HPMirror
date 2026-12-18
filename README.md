# Mirror

Dua arah, lewat Wi-Fi atau USB, dengan suara:

- **HP → Komputer**: layar HP tampil di komputer Windows, bisa dikontrol dari PC.
- **Komputer → HP**: layar komputer tampil di HP (tampilan dan suara saja).

Aplikasi HP dan aplikasi komputer sama-sama bernama "Mirror" dan punya dua tab itu.

- `android/` : aplikasi HP (Java, MediaProjection + H.264), Android 5.0 ke atas
- `windows/` : aplikasi komputer (Go, tampilan di Edge/Chrome)

## Build

**GitHub Actions (opsional):** tambahkan dulu file `.github/workflows/build.yml`. Setelah itu setiap push menjalankan build. Unduh hasilnya di tab *Actions*, pilih run, bagian *Artifacts*.
APK dari tiap run ditandatangani dengan kunci baru, jadi hapus dulu versi lama di HP sebelum memasang. Hasil dari Actions masih bernama HPMirror.exe dan HPMirror.apk (nama di build.yml); isinya sama dengan Mirror.exe dan Mirror.apk.

**Manual (Ubuntu):**

    sudo apt install android-sdk-platform-23 aapt dalvik-exchange apksigner zipalign
    OUT=Mirror.apk sh android/build.sh
    cd windows && go test ./... && GOOS=windows GOARCH=amd64 go build -o ../Mirror.exe .

## Pemakaian

```text
PASANG
1. Komputer: simpan Mirror.exe di satu folder, lalu jalankan. Jendela tampilan terbuka
   lewat Edge/Chrome. Biarkan jendela hitam (konsol) tetap terbuka.
   - Windows SmartScreen bisa memperingatkan karena file belum bertanda tangan penerbit.
   - Saat Windows Firewall bertanya, izinkan hanya untuk jaringan Private.
2. HP: salin Mirror.apk, buka, lalu pasang (izinkan pemasangan dari sumber tersebut).
   Android bisa memberi peringatan karena aplikasi tidak dari Play Store.

SAMBUNG LEWAT WI-FI
1. HP dan PC di Wi-Fi yang sama.
2. Di HP, tab "HP → Komputer": pilih "Wi-Fi", isi alamat IP dan kode 6 angka dari layar PC, tekan Mulai.
3. Setujui izin merekam layar.

SAMBUNG LEWAT USB - cara A: USB tethering (paling mudah, tanpa unduhan tambahan)
1. Colok kabel, di HP aktifkan "Tethering USB" (menu Hotspot & tethering).
2. Alamat IP baru akan muncul di layar PC. Di HP pilih "Wi-Fi", isi IP itu dan kodenya.
   Catatan: selama tethering aktif, PC mungkin memakai kuota internet HP.

SAMBUNG LEWAT USB - cara B: USB debugging
1. Unduh "SDK Platform-Tools for Windows" dari
   https://developer.android.com/tools/releases/platform-tools
2. Ekstrak, taruh folder "platform-tools" di folder yang sama dengan Mirror.exe.
3. Di HP aktifkan Opsi Pengembang > USB debugging, colok kabel, setujui permintaan di HP.
4. Tunggu status di PC "siap". Di HP pilih "Kabel USB", tekan Mulai.
   Matikan USB debugging lagi jika sudah tidak dipakai.

LAIN-LAIN
- Tombol layar penuh ada di sisi kanan. Tab di bagian atas hilang saat layar penuh.

KOMPUTER → HP (layar komputer tampil di HP)
1. Di komputer buka tab "Komputer → HP", lalu tekan "Bagikan layar". Pilih "Seluruh layar"
   dan centang "Bagikan audio sistem" bila ingin suaranya. Jangan membagikan jendela Mirror itu sendiri.
2. Di HP buka tab "Komputer → HP", isi alamat IP dan kode yang sama (atau pilih USB),
   tekan "Lihat layar komputer". Layar HP berputar ke mendatar. Tombol Kembali menutupnya.
3. Volume suara diatur dengan tombol volume HP. Layar yang dibagikan paling besar 1920 x 1080.
4. Menekan "Berhenti" di komputer, atau "Hentikan berbagi" milik browser, mengakhiri berbagi.
   HP tetap tersambung dan menunggu sampai komputer membagikan layar lagi.
5. Hanya tampilan dan suara; HP belum bisa mengontrol komputer.

SUARA (Android 10 ke atas)
- Di HP biarkan "Kirim suara" tercentang dan izinkan akses rekam audio.
- Di PC suara otomatis hidup (klik sekali di jendela bila belum terdengar). Volume diatur
  dengan satu penggeser di sisi kanan (ada angka persennya); ikon speaker untuk mematikan suara.
- Yang dikirim suara media dan game. Sebagian aplikasi melarang suaranya direkam.
- "Senyapkan speaker HP" membuat volume media HP 0 selama mirroring, lalu dikembalikan.
  Pada sebagian HP, suara di PC ikut hilang saat volume HP 0: matikan pilihan itu.

KONTROL DARI PC (butuh USB debugging dan folder platform-tools, juga saat video lewat Wi-Fi)
- Klik = ketuk, tahan = tekan lama, seret = geser, roda mouse = gulir.
- Klik kanan atau Esc = Kembali. Keyboard mengetik ke kolom yang aktif di HP (huruf ASCII saja).
- Tombol Kembali, Beranda, dan Aplikasi ada di bawah layar seperti di Android.
  Daya, volume, dan layar penuh ada di sisi kanan.
- Gerakan baru dikirim setelah tombol mouse dilepas, jadi tidak cocok untuk main game.
- Video lewat Wi-Fi tidak dienkripsi. Pakai di jaringan yang Anda percaya.
- Aplikasi yang melarang rekam layar (misalnya perbankan) akan tampil hitam.
```
