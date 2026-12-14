#!/usr/bin/env bash
set -Eeuo pipefail
trap 'status=$?; echo "Smoke test failed at line ${LINENO} (exit ${status})" >&2' ERR
IMAGE="${1:-sun-panel-next:ci}"
PORT="${SUN_PANEL_SMOKE_PORT:-39002}"
NAME="sun-panel-next-smoke-$$"
DATA="$(mktemp -d)"
WORK="$(mktemp -d)"
TOKEN="$(openssl rand -hex 32)"
COOKIE="$WORK/cookies.txt"
BASE="http://127.0.0.1:$PORT"
cleanup(){ docker rm -f "$NAME" >/dev/null 2>&1 || true; sudo rm -rf "$DATA" "$WORK"; }
trap cleanup EXIT
sudo chown 10001:10001 "$DATA"
docker run -d --name "$NAME" -p "127.0.0.1:$PORT:3002" \
  -v "$DATA:/app/data" \
  -e APP_ENV=production -e APP_PORT=3002 \
  -e APP_BASE_URL="$BASE" -e BOOTSTRAP_TOKEN="$TOKEN" \
  -e DB_DRIVER=sqlite -e DB_SQLITE_PATH=/app/data/sun-panel-next.db \
  -e MICRO_APP_STORAGE_DIR=/app/data/micro-apps \
  -e COOKIE_SECURE=false -e COOKIE_SAME_SITE=strict \
  "$IMAGE" >/dev/null
ready=0
for _ in $(seq 1 60); do
  if curl -fsS "$BASE/api/v1/health" >/dev/null 2>&1; then ready=1; break; fi
  sleep 2
done
if [[ "$ready" != "1" ]]; then docker logs "$NAME"; echo "container did not become healthy" >&2; exit 1; fi
expected_version="$(cat "$(dirname "$0")/../VERSION" 2>/dev/null || true)"
if [[ -n "$expected_version" ]]; then
  reported_version="$(curl -fsS "$BASE/api/v1/health" | jq -r '.version')"
  if [[ "$reported_version" != "$expected_version" ]]; then
    echo "image reports version '$reported_version', expected '$expected_version' (build is missing -X main.version)" >&2
    exit 1
  fi
fi
curl -fsS "$BASE/" > "$WORK/index.html"
if ! grep -qi "Sun-Panel Next" "$WORK/index.html"; then echo "Unexpected frontend response:" >&2; head -c 300 "$WORK/index.html" >&2; exit 1; fi
public_status="$(curl -s -o /dev/null -w '%{http_code}' "$BASE/api/v1/public/dashboard")"
[[ "$public_status" == "404" ]]
bootstrap_payload="$(jq -n --arg token "$TOKEN" --arg email "smoke@example.test" --arg name "Smoke Admin" --arg password "smoke-password-123" '{token:$token,email:$email,display_name:$name,password:$password}')"
curl -fsS -X POST "$BASE/api/v1/auth/bootstrap" -H 'Content-Type: application/json' -d "$bootstrap_payload" > "$WORK/bootstrap.json"
login_payload='{"email":"smoke@example.test","password":"smoke-password-123"}'
curl -fsS -X POST "$BASE/api/v1/auth/login" -H 'Content-Type: application/json' -c "$COOKIE" -b "$COOKIE" -d "$login_payload" > "$WORK/login.json"
curl -fsS "$BASE/api/v1/auth/me" -b "$COOKIE" > "$WORK/me.json"
jq -e '.data.permissions | index("system.admin") != null' "$WORK/me.json" >/dev/null
curl -fsS "$BASE/api/v1/dashboard" -b "$COOKIE" > "$WORK/dashboard.json"
group_id="$(curl -fsS -X POST "$BASE/api/v1/dashboard/groups" -H 'Content-Type: application/json' -b "$COOKIE" -d '{"title":"Smoke Group"}' | jq -r '.data.id')"
[[ "$group_id" != "null" && -n "$group_id" ]]
curl -fsS -X POST "$BASE/api/v1/dashboard/groups/$group_id/cards" -H 'Content-Type: application/json' -b "$COOKIE" -d '{"title":"Smoke public link","url":"https://example.com","description":"CI persistence check","icon":"↗","kind":"link","size":"1x1","is_public":true}' > "$WORK/card.json"
curl -fsS -X PUT "$BASE/api/v1/admin/settings/public_access_enabled" -H 'Content-Type: application/json' -b "$COOKIE" -d '{"value":true}' > "$WORK/settings.json"
curl -fsS "$BASE/api/v1/public/dashboard" > "$WORK/public.json"
jq -e '.data.groups[].cards[] | select(.title=="Smoke public link")' "$WORK/public.json" >/dev/null
docker restart "$NAME" >/dev/null
ready=0
for _ in $(seq 1 60); do
  if curl -fsS "$BASE/api/v1/health" >/dev/null 2>&1; then ready=1; break; fi
  sleep 2
done
[[ "$ready" == "1" ]]
curl -fsS "$BASE/api/v1/auth/me" -b "$COOKIE" > "$WORK/me-after-restart.json"
curl -fsS "$BASE/api/v1/dashboard" -b "$COOKIE" > "$WORK/dashboard-after-restart.json"
jq -e --argjson id "$group_id" '.data.groups[] | select(.id==$id)' "$WORK/dashboard-after-restart.json" >/dev/null
curl -fsS "$BASE/api/v1/public/dashboard" > "$WORK/public-after-restart.json"
jq -e '.data.groups[].cards[] | select(.title=="Smoke public link")' "$WORK/public-after-restart.json" >/dev/null
echo "Container smoke test passed: bootstrap, login, RBAC, public access, static frontend and SQLite persistence."
