#!/usr/bin/env sh
set -eu

[ "$(id -u)" = 0 ] || { echo "run with sudo: sudo sh deploy/updater/install.sh" >&2; exit 1; }
command -v systemctl >/dev/null 2>&1 || { echo "error: systemd is required" >&2; exit 1; }

root=$(cd "$(dirname "$0")/../.." && pwd)
user=${SUDO_USER:-$(stat -c %U "$root")}
state="$root/deploy/state"

install -d -o "$user" -m 755 "$state" "$state/out"
install -d -o "$user" -m 1777 "$state/in"
if [ ! -s "$state/out/deployed" ]; then
  su "$user" -c "git -C '$root' rev-parse HEAD" > "$state/out/deployed"
  chown "$user" "$state/out/deployed"
fi

cat > /etc/systemd/system/xpense-updater.service <<UNIT
[Unit]
Description=XPense updater
After=docker.service network-online.target
Wants=network-online.target

[Service]
Type=oneshot
User=$user
WorkingDirectory=$root
ExecStart=/bin/sh $root/deploy/updater/update.sh
TimeoutStartSec=1800
UNIT

cat > /etc/systemd/system/xpense-updater.path <<UNIT
[Unit]
Description=Run the XPense updater when the app asks for it

[Path]
PathExists=$state/in/request
Unit=xpense-updater.service

[Install]
WantedBy=multi-user.target
UNIT

cat > /etc/systemd/system/xpense-updater.timer <<UNIT
[Unit]
Description=Look for XPense updates

[Timer]
OnBootSec=2min
OnUnitActiveSec=6h

[Install]
WantedBy=timers.target
UNIT

systemctl daemon-reload
systemctl enable --now xpense-updater.path xpense-updater.timer
systemctl start xpense-updater.service
echo "in-app updates are enabled for $root (user $user)"
