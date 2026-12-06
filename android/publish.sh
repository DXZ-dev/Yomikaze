#!/bin/bash
# Compila, firma y publica la APK en el servidor. Las apps instaladas avisan y se actualizan solas.
# Uso: ./publish.sh "notas de la versión"   (sube versionCode/versionName en app/build.gradle.kts antes)
set -e
cd "$(dirname "$0")"
# Rutas de este servidor (SDK con licencias en /opt/android-sdk, Gradle en /opt/gradle, Java 17).
export JAVA_HOME=${JAVA_HOME:-/usr/lib/jvm/java-17-openjdk-amd64} ANDROID_HOME=${ANDROID_HOME:-/opt/android-sdk} PATH=/opt/gradle/bin:$PATH
SIGN_ENV=${MK_SIGN_ENV:-/root/.config/megumikun-sign.env}
if [ ! -f "$SIGN_ENV" ]; then
  echo "Falta la clave de firma ($SIGN_ENV)." >&2
  echo "Copia desde el servidor anterior el keystore (alias megumikun) y crea ese archivo con:" >&2
  echo "  MK_KEYSTORE=/ruta/release.jks   MK_STOREPASS=tu_contraseña" >&2
  echo "Sin la MISMA clave, las apps ya instaladas no podrán actualizarse." >&2
  exit 1
fi
set -a; . "$SIGN_ENV"; set +a
gradle --no-daemon -q :app:assembleFullRelease
VC=$(sed -n 's/.*versionCode = \([0-9]*\).*/\1/p' app/build.gradle.kts | head -1)
VN=$(sed -n 's/.*versionName = "\(.*\)".*/\1/p' app/build.gradle.kts | head -1)
DATA=${MANGAKU_DATA:-/root/mangaku/data}
cp app/build/outputs/apk/full/release/app-full-release.apk "$DATA/megumikun.apk.new" && mv "$DATA/megumikun.apk.new" "$DATA/megumikun.apk"
python3 -c "import json,sys;json.dump({'versionCode':$VC,'versionName':'$VN','notes':sys.argv[1],'minSupported':1},open('$DATA/megumikun.json','w'),ensure_ascii=False)" "${1:-}"
echo "Publicada Yomikaze $VN (código $VC)"
