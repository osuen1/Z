#!/bin/sh
# Создаёт .env для одного Linux-сервера с публичным IPv4.
set -eu
host=${1:-}
ip=${2:-}
case "$host" in
  ""|*[!a-zA-Z0-9.-]*|.*|*.) echo "Укажите домен без https:// и пути" >&2; exit 1 ;;
esac
if ! printf '%s\n' "$ip" | awk -F. 'NF!=4 {exit 1} {for(i=1;i<=4;i++) if($i!~/^[0-9]+$/ || $i>255) exit 1}'; then
  echo "Укажите публичный IPv4 сервера вторым аргументом" >&2
  exit 1
fi
case "$ip" in
  ""|*[!0-9.]*) echo "Нужен IPv4" >&2; exit 1 ;;
esac
cd "$(dirname "$0")"
if [ -e .env ]; then
  echo ".env уже существует. Проверьте его параметры вручную." >&2
  exit 1
fi
umask 077
set -C
secret=$(openssl rand -hex 32)
cat > .env <<CONFIG
COMPOSE_PROFILES=https,turn
TRUST_PROXY=true
PUBLIC_URL=https://$host
TURN_HOST=$host
TURN_IP=$ip
STUN_URL=stun:$host:3478
TURN_URLS=turn:$host:3478?transport=udp,turn:$host:3478?transport=tcp
TURN_SECRET=$secret
CONFIG
echo ".env создан. Для запуска выполните docker compose up -d --build"
