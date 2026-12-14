#!/usr/bin/env sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
cd "$root"

domain=""
port=""
bind=""
while [ $# -gt 0 ]; do
  case "$1" in
    --domain) domain="$2"; shift 2 ;;
    --port) port="$2"; shift 2 ;;
    --local-only) bind="127.0.0.1"; shift ;;
    -h|--help)
      echo "usage: deploy.sh [--domain example.com] [--port 8080] [--local-only]"
      exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
done

command -v docker >/dev/null 2>&1 || { echo "error: docker is not installed" >&2; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "error: docker compose v2 is not available" >&2; exit 1; }

random_token() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 24
  else
    head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n'
  fi
}

set_env() {
  if grep -q "^$1=" .env; then
    sed -i.bak "s|^$1=.*|$1=$2|" .env && rm -f .env.bak
  else
    printf '%s=%s\n' "$1" "$2" >> .env
  fi
}

if [ ! -f .env ]; then
  umask 077
  printf 'XPENSE_SETUP_TOKEN=%s\nXPENSE_PORT=8080\nXPENSE_BIND=0.0.0.0\nXPENSE_TRUST_PROXY=0\nTZ=%s\n' "$(random_token)" "${TZ:-UTC}" > .env
  echo "created .env with a new setup token"
fi
grep -q '^XPENSE_SETUP_TOKEN=..*' .env || set_env XPENSE_SETUP_TOKEN "$(random_token)"

[ -n "$port" ] && set_env XPENSE_PORT "$port"
[ -n "$bind" ] && set_env XPENSE_BIND "$bind"
if [ -n "$domain" ]; then
  set_env XPENSE_DOMAIN "$domain"
  set_env XPENSE_TRUST_PROXY 1
  set_env XPENSE_BIND 127.0.0.1
  set_env COMPOSE_PROFILES https
fi

mkdir -p deploy/state/in deploy/state/out
chmod 1777 deploy/state/in 2>/dev/null || echo "warning: deploy/state/in is not writable by the app; in-app updates need deploy/updater/install.sh" >&2

docker compose up -d --build
"$here/verify.sh"
git rev-parse HEAD > deploy/state/out/deployed 2>/dev/null || true
