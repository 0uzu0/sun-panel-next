#!/usr/bin/env bash
# Create a consistent backup of the deployment: SQLite database and micro-app files from
# ./data, plus .env (which holds secrets, hence umask 077 and mode 600).
#
#   sudo ./scripts/backup.sh                 # writes to ./backups/sun-panel-backup-<UTC stamp>.tar.gz
#   sudo ./scripts/backup.sh /path/out.tgz   # explicit destination
#
# Environment:
#   BACKUP_DIR       directory for default destinations (default: <repo>/backups)
#   RETENTION_DAYS   prune older sun-panel-backup-*.tar.gz files (default: 14, 0 disables)
#   COMPOSE_FILES    space separated compose files (default: docker-compose.yml)
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ ! -f .env ]]; then echo "Missing .env; copy .env.example and configure it first." >&2; exit 1; fi

COMPOSE_FILES="${COMPOSE_FILES:-docker-compose.yml}"
compose() { local args=() file; for file in $COMPOSE_FILES; do args+=(-f "$file"); done; docker compose "${args[@]}" "$@"; }

umask 077
BACKUP_DIR="${BACKUP_DIR:-$ROOT/backups}"
RETENTION_DAYS="${RETENTION_DAYS:-14}"
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR"

STAMP="$(date -u +%Y%m%d-%H%M%S)"
OUTPUT="${1:-$BACKUP_DIR/sun-panel-backup-$STAMP.tar.gz}"
mkdir -p "$(dirname "$OUTPUT")"

TMP="$(mktemp -d)"
STOPPED=0
cleanup() {
  local code=$?
  if [[ "$STOPPED" == "1" ]]; then
    compose start sun-panel >/dev/null 2>&1 || echo "Warning: failed to restart sun-panel; run 'docker compose start sun-panel'." >&2
  fi
  rm -rf "$TMP"
  exit "$code"
}
trap cleanup EXIT

DRIVER="$(awk -F= '$1=="DB_DRIVER"{sub(/^[^=]*=/,"");print;exit}' .env | tr -d '\r" ' )"
if [[ -z "$DRIVER" ]]; then DRIVER=sqlite; fi

if [[ "$DRIVER" == "mysql" ]]; then
  if ! compose ps --status running --services 2>/dev/null | grep -qx mysql; then
    echo "MySQL container is not running; start the stack before backing up." >&2
    exit 1
  fi
  compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --single-transaction --routines --triggers --events --user="$MYSQL_USER" "$MYSQL_DATABASE"' > "$TMP/db.sql"
  if [[ ! -s "$TMP/db.sql" ]]; then echo "mysqldump produced an empty dump; aborting." >&2; exit 1; fi
  # Keep the archive layout identical to the SQLite one (data/ + .env) so restore.sh can
  # treat every backup the same way, even when no micro-app files exist yet.
  DATA_SRC="$ROOT/data"
  if [[ ! -d "$DATA_SRC" ]]; then DATA_SRC="$TMP/data"; mkdir -p "$DATA_SRC"; fi
  tar -czf "$OUTPUT" -C "$(dirname "$DATA_SRC")" data -C "$ROOT" .env -C "$TMP" db.sql
else
  # Stop the application so the SQLite file is not modified while it is archived.
  compose stop sun-panel >/dev/null
  STOPPED=1
  if [[ ! -d data ]]; then echo "Missing ./data directory; nothing to back up." >&2; exit 1; fi
  tar -czf "$OUTPUT" -C "$ROOT" data .env
fi

chmod 600 "$OUTPUT"
# Fail loudly instead of leaving a truncated archive behind.
if ! tar -tzf "$OUTPUT" >/dev/null 2>&1; then
  echo "Backup archive is not readable: $OUTPUT" >&2
  exit 1
fi

if [[ "$RETENTION_DAYS" =~ ^[0-9]+$ ]] && (( RETENTION_DAYS > 0 )); then
  find "$BACKUP_DIR" -maxdepth 1 -type f -name 'sun-panel-backup-*.tar.gz' -mtime "+$RETENTION_DAYS" -delete
fi

printf '%s\n' "$OUTPUT"
