#!/usr/bin/env bash
# Installs or upgrades NotifyCenter as a systemd service on Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/iprodev/NotifyCenter/main/scripts/install.sh | sudo bash
#
# Options (environment variables):
#   NC_VERSION=1.2.3   install this version instead of the latest release
#   NC_PORT=8080       port to listen on (first install only)
#
# Running it again upgrades the binary and keeps your data and settings.
set -euo pipefail

REPO="iprodev/NotifyCenter"
BIN="/usr/local/bin/notifycenter"
DATA_DIR="/var/lib/notifycenter"
ENV_FILE="/etc/notifycenter.env"
UNIT="/etc/systemd/system/notifycenter.service"
PORT="${NC_PORT:-8080}"

say() { printf '\033[1;34m==>\033[0m %s\n' "$*"; }
die() { printf '\033[1;31merror:\033[0m %s\n' "$*" >&2; exit 1; }

[ "$(id -u)" -eq 0 ] || die "run as root, e.g. with: curl -fsSL … | sudo bash"
[ "$(uname -s)" = "Linux" ] || die "this installer supports Linux only; download a release for other systems"
command -v systemctl >/dev/null || die "systemd is required"
command -v curl >/dev/null || die "curl is required"
command -v tar >/dev/null || die "tar is required"

case "$(uname -m)" in
  x86_64 | amd64) ARCH=amd64 ;;
  aarch64 | arm64) ARCH=arm64 ;;
  armv7l | armv7*) ARCH=armv7 ;;
  i386 | i686) ARCH=386 ;;
  *) die "unsupported CPU: $(uname -m)" ;;
esac

if [ -n "${NC_VERSION:-}" ]; then
  VERSION="${NC_VERSION#v}"
else
  say "Looking up the latest release"
  VERSION="$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n1)"
  [ -n "$VERSION" ] || die "could not find a release; set NC_VERSION"
fi

NAME="notifycenter_${VERSION}_linux_${ARCH}"
URL="https://github.com/$REPO/releases/download/v$VERSION"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

say "Downloading NotifyCenter v$VERSION for linux/$ARCH"
curl -fsSL -o "$TMP/$NAME.tar.gz" "$URL/$NAME.tar.gz" || die "download failed: $URL/$NAME.tar.gz"
curl -fsSL -o "$TMP/checksums.txt" "$URL/checksums.txt" || die "could not download checksums"
(cd "$TMP" && grep " $NAME.tar.gz\$" checksums.txt | sha256sum -c --quiet -) || die "checksum mismatch"
tar -C "$TMP" -xzf "$TMP/$NAME.tar.gz"
install -m 0755 "$TMP/$NAME/notifycenter" "$BIN"

if ! id notifycenter >/dev/null 2>&1; then
  say "Creating the notifycenter system user"
  useradd --system --home-dir "$DATA_DIR" --shell /usr/sbin/nologin notifycenter 2>/dev/null \
    || adduser --system --home "$DATA_DIR" --no-create-home --disabled-login notifycenter
fi
mkdir -p "$DATA_DIR"
chown notifycenter: "$DATA_DIR"
chmod 0700 "$DATA_DIR"

FIRST_INSTALL=0
if [ ! -f "$ENV_FILE" ]; then
  FIRST_INSTALL=1
  cat > "$ENV_FILE" <<EOF
# NotifyCenter settings. Restart after changes: systemctl restart notifycenter
NC_ADDR=:$PORT
NC_DATA_DIR=$DATA_DIR
# NC_ADMIN_PASSWORD=          # set to fix the admin password (8+ characters)
# NC_ADMIN_TOKEN=             # optional bearer token with full API access (16+ characters)
# NC_TRUST_PROXY=true         # behind nginx, Caddy or Cloudflare Tunnel on this machine; or cloudflare, or proxy IPs/CIDRs
# NC_PUBLIC_URL=https://notify.example.com
# NC_RETENTION_DAYS=90
# NC_PERSONAL_DAYS=180
# NC_DELIVERY_DAYS=30
# NC_ANALYTICS_DAYS=90
# NC_POLL_INTERVAL=60s
# NC_TLS_CERT=/path/fullchain.pem
# NC_TLS_KEY=/path/privkey.pem
# NC_TELEGRAM_BOT_TOKEN=      # or connect the bot in the admin panel
# NC_SMTP_HOST=smtp.example.com   # mail server for notifications by email; or set it in the admin panel
# NC_SMTP_USERNAME=
# NC_SMTP_PASSWORD=
# NC_SMTP_FROM=notify@example.com
# NC_WEBPUSH_CONTACT=mailto:you@example.com
EOF
  chmod 0640 "$ENV_FILE"
  chown root:notifycenter "$ENV_FILE"
fi
if [ -f "$DATA_DIR/notifycenter.db" ]; then
  chmod 0600 "$DATA_DIR"/notifycenter.db* 2>/dev/null || true
fi

cat > "$UNIT" <<EOF
[Unit]
Description=NotifyCenter in-app notification server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=notifycenter
Group=notifycenter
EnvironmentFile=$ENV_FILE
ExecStart=$BIN serve
Restart=on-failure
RestartSec=3
LimitNOFILE=65536
UMask=0077
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ProtectKernelTunables=true
ProtectKernelModules=true
ProtectControlGroups=true
RestrictSUIDSGID=true
LockPersonality=true
ReadWritePaths=$DATA_DIR
AmbientCapabilities=CAP_NET_BIND_SERVICE
CapabilityBoundingSet=CAP_NET_BIND_SERVICE

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable notifycenter >/dev/null 2>&1
systemctl restart notifycenter
sleep 2
systemctl is-active --quiet notifycenter || { journalctl -u notifycenter -n 30 --no-pager; die "the service did not start"; }

ADDR_PORT="$(sed -n 's/^NC_ADDR=.*:\([0-9]*\)$/\1/p' "$ENV_FILE" | tail -n1)"
IP="$(curl -fsS --max-time 5 https://api.ipify.org 2>/dev/null || hostname -I 2>/dev/null | awk '{print $1}')"
echo
say "NotifyCenter v$VERSION is running"
echo "    Admin panel:  http://${IP:-your-server-ip}:${ADDR_PORT:-$PORT}/admin/"
if [ "$FIRST_INSTALL" = 1 ]; then
  PASS="$(journalctl -u notifycenter --no-pager -n 50 | sed -n 's/.*admin password (shown once): \([^ ]*\).*/\1/p' | tail -n1)"
  [ -n "$PASS" ] && echo "    Password:     $PASS   (change it in Settings)"
fi
echo "    Settings:     $ENV_FILE"
echo "    Logs:         journalctl -u notifycenter -f"
echo
