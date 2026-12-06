#!/bin/bash
# Compila, firma y publica la APK en el servidor. Las apps instaladas avisan y se actualizan solas.
# Uso: ./publish.sh "notas de la versión"   (sube versionCode/versionName en app/build.gradle.kts antes)
set -e
cd "$(dirname "$0")"
export JAVA_HOME=$(dirname $(dirname $(readlink -f $(which java)))) ANDROID_HOME=/root/tools/android PATH=/root/tools/gradle-8.9/bin:$PATH
set -a; . /root/.config/megumikun-sign.env; set +a
gradle --no-daemon -q :app:assembleFullRelease
VC=$(sed -n 's/.*versionCode = \([0-9]*\).*/\1/p' app/build.gradle.kts | head -1)
VN=$(sed -n 's/.*versionName = "\(.*\)".*/\1/p' app/build.gradle.kts | head -1)
DATA=${MANGAKU_DATA:-/root/mangaku/data}
cp app/build/outputs/apk/full/release/app-full-release.apk "$DATA/megumikun.apk.new" && mv "$DATA/megumikun.apk.new" "$DATA/megumikun.apk"
python3 -c "import json,sys;json.dump({'versionCode':$VC,'versionName':'$VN','notes':sys.argv[1],'minSupported':1},open('$DATA/megumikun.json','w'),ensure_ascii=False)" "${1:-}"
echo "Publicada Yomikaze $VN (código $VC)"
