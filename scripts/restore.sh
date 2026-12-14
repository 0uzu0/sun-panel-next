#!/usr/bin/env bash
# Restore a backup produced by scripts/backup.sh.
#
#   sudo ./scripts/restore.sh ./backups/sun-panel-backup-YYYYMMDD-HHMMSS.tar.gz
#
# Before touching anything the script creates a fresh backup of the current state and
# rolls back to it if the restore fails. Set SUN_PANEL_SKIP_PREBACKUP=1 to skip that.
# Set COMPOSE_FILES to point at a different compose file set (default: docker-compose.yml).
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

ARCHIVE="${1:-}"
if [[ -z "$ARCHIVE" || ! -f "$ARCHIVE" ]]; then echo "Usage: scripts/restore.sh BACKUP.tar.gz" >&2; exit 2; fi
ARCHIVE="$(cd "$(dirname "$ARCHIVE")" && pwd)/$(basename "$ARCHIVE")"

COMPOSE_FILES="${COMPOSE_FILES:-docker-compose.yml}"
compose() { local args=() file; for file in $COMPOSE_FILES; do args+=(-f "$file"); done; docker compose "${args[@]}" "$@"; }

umask 077
TMP="$(mktemp -d)"
cleanup() { rm -rf "$TMP"; }
trap cleanup EXIT

# Reject archives that contain links, devices or absolute/parent paths before extracting.
if ! tar -tvzf "$ARCHIVE" | awk '{kind=substr($0,1,1); if (kind!="-" && kind!="d") exit 1}'; then
  echo "Backup contains unsupported links or special files." >&2
  exit 1
fi
while IFS= read -r item; do
  case "$item" in
    /*|..|../*|*/..|*/../*) echo "Unsafe path in backup: $item" >&2; exit 1 ;;
  esac
done < <(tar -tzf "$ARCHIVE")
tar -xzf "$ARCHIVE" -C "$TMP" --no-same-owner
if [[ ! -d "$TMP/data" || ! -f "$TMP/.env" ]]; then echo "Backup must contain data/ and .env" >&2; exit 1; fi

PRE_BACKUP=""
if [[ "${SUN_PANEL_SKIP_PREBACKUP:-0}" != "1" ]]; then
  # backup.sh prints only the archive path on stdout.
  PRE_BACKUP="$(scripts/backup.sh | tail -n1)"
fi

rollback() {
  local code=$?
  trap - EXIT
  if [[ "$code" -ne 0 && -n "$PRE_BACKUP" && -f "$PRE_BACKUP" ]]; then
    echo "Restore failed; attempting rollback from $PRE_BACKUP" >&2
    SUN_PANEL_SKIP_PREBACKUP=1 scripts/restore.sh "$PRE_BACKUP" || echo "Automatic rollback failed; preserve $PRE_BACKUP for manual recovery." >&2
  fi
  rm -rf "$TMP"
  exit "$code"
}
trap rollback EXIT

compose stop sun-panel
rm -rf "$ROOT/data"
cp -a "$TMP/data" "$ROOT/data"
cp "$TMP/.env" "$ROOT/.env"
chmod 600 "$ROOT/.env"
# The container runs as UID/GID 10001; a backup taken elsewhere would otherwise be unreadable.
if [[ "$(id -u)" == "0" ]]; then
  chown -R 10001:10001 "$ROOT/data"
else
  echo "Warning: not running as root; ./data may need 'sudo chown -R 10001:10001 data'." >&2
fi

DRIVER="$(awk -F= '$1=="DB_DRIVER"{sub(/^[^=]*=/,"");print;exit}' .env | tr -d '\r" ' )"
if [[ -z "$DRIVER" ]]; then DRIVER=sqlite; fi

if [[ "$DRIVER" == "mysql" ]]; then
  if [[ ! -s "$TMP/db.sql" ]]; then echo "MySQL backup is missing db.sql" >&2; exit 1; fi
  compose up -d mysql
  ready=0
  for _ in $(seq 1 60); do
    if compose exec -T mysql sh -c 'if [ -n "$MYSQL_ROOT_PASSWORD" ]; then MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqladmin ping -h127.0.0.1 -uroot --silent; else MYSQL_PWD="$MYSQL_PASSWORD" mysqladmin ping -h127.0.0.1 -u"$MYSQL_USER" --silent; fi' >/dev/null 2>&1; then
      ready=1; break
    fi
    sleep 2
  done
  if [[ "$ready" != "1" ]]; then echo "MySQL did not become ready; aborting import." >&2; exit 1; fi
  compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --user="$MYSQL_USER" "$MYSQL_DATABASE"' < "$TMP/db.sql"
  compose start sun-panel
else
  compose start sun-panel
fi
trap - EXIT
rm -rf "$TMP"
echo "Restore completed. Previous-state backup: ${PRE_BACKUP:-not-created}"
