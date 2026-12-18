#!/bin/sh
# Build APK di Ubuntu: apt install android-sdk-platform-23 aapt dalvik-exchange apksigner zipalign
set -eu
cd "$(dirname "$0")"
JAR=/usr/lib/android-sdk/platforms/android-23/android.jar
rm -rf build && mkdir -p build/classes
javac -nowarn -source 8 -target 8 -bootclasspath "$JAR" -d build/classes src/id/hpmirror/*.java
dalvik-exchange --dex --output=build/classes.dex build/classes
aapt package -f -M AndroidManifest.xml -S res -I "$JAR" -F build/unsigned.apk
(cd build && aapt add unsigned.apk classes.dex >/dev/null)
zipalign -f 4 build/unsigned.apk build/aligned.apk
KEY=${KEYSTORE:-$HOME/.hpmirror.jks}
[ -f "$KEY" ] || keytool -genkeypair -keystore "$KEY" -storepass android -keypass android -alias a -keyalg RSA -keysize 2048 -validity 10000 -dname CN=HPMirror
apksigner sign --ks "$KEY" --ks-pass pass:android --out ../${OUT:-HPMirror.apk} build/aligned.apk
