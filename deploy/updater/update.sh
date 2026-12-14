#!/usr/bin/env sh
set -u
umask 022

root=$(cd "$(dirname "$0")/../.." && pwd)
state="$root/deploy/state"
request="$state/in/request"
out="$state/out"

deployed() {
  if [ -s "$out/deployed" ]; then
    cat "$out/deployed"
  else
    git rev-parse HEAD
  fi
}

write_status() {
  current=$(deployed)
  tmp="$out/.status.$$"
  {
    echo "state=$1"
    echo "message=$2"
    echo "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
    echo "current=$(git log -1 --format=%h "$current")"
    echo "current_date=$(git log -1 --format=%cI "$current")"
    echo "current_subject=$(git log -1 --format=%s "$current")"
    echo "latest=$(git log -1 --format=%h '@{u}')"
    echo "latest_date=$(git log -1 --format=%cI '@{u}')"
    echo "latest_subject=$(git log -1 --format=%s '@{u}')"
    echo "behind=$(git rev-list --count "$current..@{u}")"
    git log -n 20 --format='change=%s' "$current..@{u}"
  } > "$tmp"
  mv "$tmp" "$out/status"
}

fail() {
  echo "update failed: $1" >&2
  write_status failed "$1"
  exit 1
}

apply() {
  old=$(deployed)
  target=$(git rev-parse '@{u}')
  if [ "$old" = "$target" ]; then
    write_status idle "Уже установлена последняя версия"
    return
  fi
  git diff --quiet HEAD -- || fail "В папке приложения на сервере есть изменённые файлы"

  write_status updating "Скачиваю новую версию"
  git merge --quiet --ff-only "$target" || fail "История на сервере разошлась с GitHub"

  write_status updating "Собираю новую версию, это займёт несколько минут"
  if ! docker compose build xpense; then
    git reset --quiet --keep "$old"
    fail "Сборка не удалась, работает прежняя версия"
  fi

  write_status updating "Перезапускаю приложение"
  if docker compose up -d && sh skills/deploy-xpense/scripts/verify.sh >/dev/null; then
    git diff --quiet "$old" "$target" -- deploy/Caddyfile || docker compose restart caddy
    echo "$target" > "$out/deployed"
    docker image prune --force >/dev/null 2>&1
    docker builder prune --force --filter until=168h >/dev/null 2>&1
    write_status idle "Обновление установлено"
  else
    git reset --quiet --keep "$old"
    docker compose up -d --build
    fail "Новая версия не запустилась, возвращена прежняя"
  fi
}

main() {
  cd "$root" || exit 1
  action=check
  if [ -e "$request" ] || [ -L "$request" ]; then
    if [ -f "$request" ] && [ ! -L "$request" ] && [ "$(head -c 5 "$request")" = "apply" ]; then
      action=apply
    fi
    trap 'rm -rf "$request"' EXIT
  fi

  write_status checking "Проверяю обновления"
  git fetch --quiet || fail "Не удалось связаться с GitHub"

  if [ "$action" = apply ]; then
    apply
  else
    write_status idle ""
  fi
}

main
exit 0
