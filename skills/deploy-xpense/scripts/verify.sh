#!/usr/bin/env sh
set -eu

root=$(cd "$(dirname "$0")/../../.." && pwd)
cd "$root"

env_value() {
  [ -f .env ] && sed -n "s/^$1=//p" .env | tail -n 1
}

port=$(env_value XPENSE_PORT)
port=${port:-8080}
domain=$(env_value XPENSE_DOMAIN)
token=$(env_value XPENSE_SETUP_TOKEN)
base="http://127.0.0.1:$port"

fetch() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsS --max-time 5 "$1"
  else
    wget -qO- -T 5 "$1"
  fi
}

printf 'waiting for %s/api/health ' "$base"
i=0
until fetch "$base/api/health" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -ge 90 ]; then
    echo
    echo "error: XPense did not become healthy in 3 minutes" >&2
    docker compose ps >&2 || true
    docker compose logs --tail 50 xpense >&2 || true
    exit 1
  fi
  printf '.'
  sleep 2
done
echo " ok"

status=$(fetch "$base/api/auth/status")
echo "auth status: $status"

if [ -n "$domain" ]; then
  url="https://$domain"
  if fetch "$url/api/health" >/dev/null 2>&1; then
    echo "https: $url is reachable"
  else
    echo "warning: $url is not reachable yet; check DNS A/AAAA records and that ports 80/443 are open" >&2
  fi
elif [ "$(env_value XPENSE_BIND)" = "127.0.0.1" ]; then
  url="http://127.0.0.1:$port"
else
  url="http://<server-ip-or-hostname>:$port"
fi

echo
echo "XPENSE_URL=$url"
case "$status" in
  *'"setup_required":true'*)
    echo "SETUP_REQUIRED=yes"
    [ -n "$token" ] && echo "XPENSE_SETUP_TOKEN=$token" ;;
  *)
    echo "SETUP_REQUIRED=no" ;;
esac
