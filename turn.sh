#!/bin/sh
set -eu
if [ "${#TURN_SECRET}" -lt 32 ]; then
  echo "Set TURN_SECRET in .env (32+ characters)" >&2
  exit 1
fi
case "$TURN_SECRET" in
  *[!A-Za-z0-9._+/=-]*) echo "Use a hex or base64 TURN_SECRET" >&2; exit 1 ;;
esac
umask 077
config=$(mktemp /tmp/turn.XXXXXXXX)
printf 'static-auth-secret=%s\n' "$TURN_SECRET" > "$config"
unset TURN_SECRET
exec turnserver -c "$config" "$@"
