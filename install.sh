#!/usr/bin/env bash
# Mangaku installer for Linux with systemd (Ubuntu, Debian, Fedora, Arch, Raspberry Pi OS...).
#
#   curl -fsSL https://raw.githubusercontent.com/DXZ-dev/Yomikaze/main/install.sh | sudo bash
#
# Options (environment variables or flags):
#   REPO=owner/mangaku   GitHub repository to download releases from
#   VERSION=v1.2.3       release to install (default: latest)
#   PORT=8080            port to listen on (first install only)
#   --update             update the binary, keep data and configuration
#   --uninstall          remove the service and binary (keeps your data)
#   --purge              with --uninstall: also delete data and configuration
#   --dry-run            print what would be done without changing anything
set -euo pipefail

REPO="${REPO:-DXZ-dev/Yomikaze}"
VERSION="${VERSION:-latest}"
PORT="${PORT:-8080}"
BIN=/usr/local/bin/mangaku
USER_NAME=mangaku
DATA_DIR=/var/lib/mangaku
CONF_DIR=/etc/mangaku
ENV_FILE="$CONF_DIR/mangaku.env"
UNIT=/etc/systemd/system/mangaku.service

ACTION=install
PURGE=0
DRY=0
for arg in "$@"; do
  case "$arg" in
    --update) ACTION=update ;;
    --uninstall) ACTION=uninstall ;;
    --purge) PURGE=1 ;;
    --dry-run) DRY=1 ;;
    -h|--help) sed -n '2,16p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "Opción desconocida: $arg" >&2; exit 2 ;;
  esac
done

c_ok=$'\033[32m'; c_warn=$'\033[33m'; c_err=$'\033[31m'; c_off=$'\033[0m'
info() { printf '%s==>%s %s\n' "$c_ok" "$c_off" "$*"; }
warn() { printf '%s!!%s %s\n' "$c_warn" "$c_off" "$*" >&2; }
die()  { printf '%sError:%s %s\n' "$c_err" "$c_off" "$*" >&2; exit 1; }
run()  { if [ "$DRY" = 1 ]; then printf '[dry-run] %s\n' "$*"; else "$@"; fi; }

[ "$(uname -s)" = Linux ] || die "Este instalador solo funciona en Linux."
if [ "$DRY" = 0 ] && [ "$(id -u)" -ne 0 ]; then
  die "Ejecútalo como root: sudo bash install.sh"
fi
command -v systemctl >/dev/null 2>&1 || die "Se necesita systemd. Usa Docker (docker-compose.yml) en sistemas sin systemd."

case "$(uname -m)" in
  x86_64|amd64) ARCH=amd64 ;;
  aarch64|arm64) ARCH=arm64 ;;
  *) die "Arquitectura no soportada: $(uname -m) (se admite amd64 y arm64)." ;;
esac

download() { # url dest
  if command -v curl >/dev/null 2>&1; then curl -fsSL --retry 3 -o "$2" "$1"
  elif command -v wget >/dev/null 2>&1; then wget -q -O "$2" "$1"
  else die "Instala curl o wget."; fi
}

# ---------------------------------------------------------------- uninstall
if [ "$ACTION" = uninstall ]; then
  info "Desinstalando Mangaku"
  run systemctl disable --now mangaku 2>/dev/null || true
  run rm -f "$UNIT" "$BIN"
  run systemctl daemon-reload
  if [ "$PURGE" = 1 ]; then
    warn "Borrando datos y configuración ($DATA_DIR, $CONF_DIR)"
    run rm -rf "$DATA_DIR" "$CONF_DIR"
    run userdel "$USER_NAME" 2>/dev/null || true
  else
    info "Tus datos se conservan en $DATA_DIR (usa --uninstall --purge para borrarlos)."
  fi
  info "Hecho."
  exit 0
fi

# ---------------------------------------------------------------- obtain binary
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
# Only trust a local checkout when this script is a real file (not "curl | bash").
SRC_DIR=""
if [ -n "${BASH_SOURCE[0]:-}" ] && [ -f "${BASH_SOURCE[0]}" ]; then
  SRC_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
fi

if [ -n "$SRC_DIR" ] && [ -x "$SRC_DIR/bin/mangaku" ]; then
  info "Usando el binario local $SRC_DIR/bin/mangaku"
  cp "$SRC_DIR/bin/mangaku" "$TMP/mangaku"
elif [ -n "$SRC_DIR" ] && [ -f "$SRC_DIR/go.mod" ] && command -v go >/dev/null 2>&1; then
  info "Compilando desde el código fuente"
  (cd "$SRC_DIR" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=local" -o "$TMP/mangaku" ./cmd/mangaku)
else
  if [ "$VERSION" = latest ]; then BASE="https://github.com/$REPO/releases/latest/download"
  else BASE="https://github.com/$REPO/releases/download/$VERSION"; fi
  ASSET="mangaku_linux_${ARCH}.tar.gz"
  info "Descargando $ASSET ($VERSION) de $REPO"
  download "$BASE/$ASSET" "$TMP/$ASSET" || die "No se pudo descargar $BASE/$ASSET. ¿Existe esa versión publicada?"
  if download "$BASE/checksums.txt" "$TMP/checksums.txt" 2>/dev/null; then
    (cd "$TMP" && grep " $ASSET\$" checksums.txt | sha256sum -c - >/dev/null) \
      || die "La verificación SHA-256 falló: el archivo descargado no es el publicado."
    info "Checksum SHA-256 verificado"
  else
    warn "No se encontró checksums.txt; se omite la verificación."
  fi
  tar -xzf "$TMP/$ASSET" -C "$TMP" mangaku
fi
chmod 0755 "$TMP/mangaku"
[ "$DRY" = 1 ] || "$TMP/mangaku" version >/dev/null || die "El binario descargado no se puede ejecutar en este sistema."

# ---------------------------------------------------------------- install / update
if [ "$ACTION" = update ] || { [ -f "$UNIT" ] && [ -x "$BIN" ]; }; then
  info "Actualizando el binario (datos y configuración intactos)"
  run install -m 0755 "$TMP/mangaku" "$BIN"
  run systemctl daemon-reload
  run systemctl restart mangaku
  info "Mangaku actualizado a $([ "$DRY" = 1 ] || "$BIN" version)."
  exit 0
fi

info "Instalando Mangaku"
if ! id "$USER_NAME" >/dev/null 2>&1; then
  run useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin "$USER_NAME"
fi
run install -d -m 0750 -o "$USER_NAME" -g "$USER_NAME" "$DATA_DIR" "$DATA_DIR/library"
run install -d -m 0755 "$CONF_DIR" "$CONF_DIR/sources"
run install -m 0755 "$TMP/mangaku" "$BIN"

if [ ! -f "$ENV_FILE" ]; then
  if [ "$DRY" = 1 ]; then echo "[dry-run] write $ENV_FILE (port $PORT)"; else
    cat > "$ENV_FILE" <<EOF
# Configuración de Mangaku. Tras editar: sudo systemctl restart mangaku
MANGAKU_ADDR=0.0.0.0:$PORT
MANGAKU_DATA=$DATA_DIR
# Coloca aquí tu manga local (CBZ/ZIP o carpetas de imágenes). La carpeta "adult" va a la zona +18.
MANGAKU_LIBRARY=$DATA_DIR/library
# Fuentes extra en JSON (ver docs/SOURCES.md)
MANGAKU_SOURCES=$CONF_DIR/sources
MANGAKU_LANGS=en,es
MANGAKU_UPDATE_HOURS=6
MANGAKU_CACHE_MB=2048
# Pon 1 si lo publicas detrás de HTTPS (proxy inverso)
MANGAKU_SECURE_COOKIE=0
# MANGAKU_SUWAYOMI=http://127.0.0.1:4567
EOF
    chmod 0644 "$ENV_FILE"
  fi
else
  info "Se conserva la configuración existente en $ENV_FILE"
fi

UNIT_SRC="$SRC_DIR/deploy/mangaku.service"
if [ -n "$SRC_DIR" ] && [ -f "$UNIT_SRC" ]; then
  run install -m 0644 "$UNIT_SRC" "$UNIT"
else
  if [ "$DRY" = 1 ]; then echo "[dry-run] write $UNIT"; else
    cat > "$UNIT" <<'EOF'
[Unit]
Description=Mangaku - servidor de manga autoalojado
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=mangaku
Group=mangaku
EnvironmentFile=-/etc/mangaku/mangaku.env
ExecStart=/usr/local/bin/mangaku
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
RestrictNamespaces=true
LockPersonality=true
SystemCallArchitectures=native
ReadWritePaths=/var/lib/mangaku
StateDirectory=mangaku
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
EOF
  fi
fi

run systemctl daemon-reload
run systemctl enable --now mangaku

# ---------------------------------------------------------------- finish
if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
  warn "ufw está activo. Para acceder desde otros equipos:  sudo ufw allow $PORT/tcp"
fi
if [ "$DRY" = 0 ]; then
  sleep 2
  if systemctl is-active --quiet mangaku; then
    info "Mangaku está funcionando."
  else
    warn "El servicio no arrancó. Revisa:  journalctl -u mangaku -n 50 --no-pager"
  fi
fi
echo
echo "  Abre en tu navegador y crea la cuenta de administrador:"
for ip in $(hostname -I 2>/dev/null | tr ' ' '\n' | grep -E '^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$' || true); do echo "    http://$ip:$PORT"; done
echo "    http://localhost:$PORT"
echo
echo "  Manga local:    copia carpetas/CBZ en $DATA_DIR/library"
echo "  Configuración:  $ENV_FILE"
echo "  Logs:           journalctl -u mangaku -f"
echo "  Actualizar:     curl -fsSL https://raw.githubusercontent.com/$REPO/main/install.sh | sudo REPO=$REPO bash -s -- --update"
echo "  Olvidé la clave: sudo -u $USER_NAME env MANGAKU_DATA=$DATA_DIR mangaku passwd <usuario> <nueva_clave>"
