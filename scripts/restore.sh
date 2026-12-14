#!/usr/bin/env bash
set -Eeuo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"
ARCHIVE="${1:-}"
if [[ -z "$ARCHIVE" || ! -f "$ARCHIVE" ]]; then echo "Usage: scripts/restore.sh BACKUP.tar.gz" >&2; exit 2; fi
umask 077
TMP="$(mktemp -d)"
cleanup(){ rm -rf "$TMP"; }
trap cleanup EXIT
if tar -tvzf "$ARCHIVE" | awk '{kind=substr($0,1,1); if (kind!="-" && kind!="d") exit 1}'; then :; else
  echo "Backup contains unsupported links or special files." >&2
  exit 1
fi
while IFS= read -r item; do
  case "$item" in /*|../*|*/../*|*/..) echo "Unsafe path in backup: $item" >&2; exit 1;; esac
done < <(tar -tzf "$ARCHIVE")
tar -xzf "$ARCHIVE" -C "$TMP" --no-same-owner
if [[ ! -d "$TMP/data" || ! -f "$TMP/.env" ]]; then echo "Backup must contain data/ and .env" >&2; exit 1; fi
PRE_BACKUP=""
if [[ "${SUN_PANEL_SKIP_PREBACKUP:-0}" != "1" ]]; then
  PRE_BACKUP="$(scripts/backup.sh)"
fi
rollback(){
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
docker compose stop sun-panel || true
rm -rf "$ROOT/data"
cp -a "$TMP/data" "$ROOT/data"
cp "$TMP/.env" "$ROOT/.env"
chmod 600 "$ROOT/.env"
DRIVER="$(awk -F= '$1=="DB_DRIVER"{print $2;exit}' .env | tr -d '\r"' )"
if [[ "$DRIVER" == "mysql" ]]; then
  if [[ ! -f "$TMP/db.sql" ]]; then echo "MySQL backup is missing db.sql" >&2; exit 1; fi
  docker compose -f docker-compose.yml -f docker-compose.mysql.yml up -d mysql
  docker compose -f docker-compose.yml -f docker-compose.mysql.yml exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --user="$MYSQL_USER" "$MYSQL_DATABASE"' < "$TMP/db.sql"
  docker compose -f docker-compose.yml -f docker-compose.mysql.yml up -d sun-panel
else
  docker compose up -d sun-panel
fi
trap - EXIT
rm -rf "$TMP"
echo "Restore completed. Previous-state backup: ${PRE_BACKUP:-not-created}"
