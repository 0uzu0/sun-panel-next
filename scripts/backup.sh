#!/usr/bin/env bash
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
if [[ ! -f .env ]]; then echo "Missing .env; copy .env.example and configure it first." >&2; exit 1; fi
umask 077
BACKUP_DIR="${BACKUP_DIR:-$ROOT/backups}"
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"
STAMP="$(date -u +%Y%m%d-%H%M%S)"
OUTPUT="${1:-$BACKUP_DIR/sun-panel-backup-$STAMP.tar.gz}"
mkdir -p "$(dirname "$OUTPUT")"
TMP="$(mktemp -d)"
STOPPED=0
cleanup(){ if [[ "$STOPPED" == "1" ]]; then docker compose start sun-panel >/dev/null; fi; rm -rf "$TMP"; }
trap cleanup EXIT
DRIVER="$(awk -F= '$1=="DB_DRIVER"{print $2;exit}' .env | tr -d '\r"' )"
if [[ "$DRIVER" == "mysql" ]]; then
  docker compose -f docker-compose.yml -f docker-compose.mysql.yml exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --single-transaction --routines --triggers --events --user="$MYSQL_USER" "$MYSQL_DATABASE"' > "$TMP/db.sql"
  tar -czf "$OUTPUT" -C "$ROOT" data .env -C "$TMP" db.sql
else
  docker compose stop sun-panel >/dev/null
  STOPPED=1
  tar -czf "$OUTPUT" -C "$ROOT" data .env
fi
chmod 600 "$OUTPUT"
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'sun-panel-backup-*.tar.gz' -mtime +14 -delete
printf '%s\n' "$OUTPUT"
