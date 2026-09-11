#!/usr/bin/env bash
# Build and (re)start the isolated OpenHands dev server.
#
# OpenHands runs in its own git worktree (see scripts/oh-pipeline.sh) so that it
# can work while the previous run is verified in the main checkout. It gets its
# own dev server on a different port, against its own database, so neither side
# replaces the other's server or pollutes the other's data. This script is safe
# to run repeatedly: it rebuilds from the current checkout and restarts.
#
#   OH_SERVER_PORT  port to listen on            (default 8082)
#   OH_DB_NAME      dev database to use          (default godo_oh)
#   DB_HOST/DB_PORT/DB_USER/DB_PASSWORD, REDIS_HOST/REDIS_PORT
#                   connection settings, defaulting to the local
#                   docker-compose development values
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
port="${OH_SERVER_PORT:-8082}"
db_name="${OH_DB_NAME:-godo_oh}"
bin="/tmp/godo-server-oh-${port}"
log="/tmp/godo-server-oh-${port}.log"

(cd "$repo_root/backend" && go build -o "$bin" ./cmd/server)

# Match this binary's exact path so the reviewer's server (a different binary
# on :8081) is never affected.
pkill -f "^${bin}( |$)" 2>/dev/null || true
for _ in $(seq 1 20); do
  pgrep -f "^${bin}( |$)" >/dev/null || break
  sleep 0.25
done

GODO_DEV=1 SERVER_PORT="$port" \
  DB_HOST="${DB_HOST:-localhost}" DB_PORT="${DB_PORT:-5434}" \
  DB_USER="${DB_USER:-godo}" DB_PASSWORD="${DB_PASSWORD:-godo}" DB_NAME="$db_name" \
  REDIS_HOST="${REDIS_HOST:-localhost}" REDIS_PORT="${REDIS_PORT:-6380}" \
  nohup "$bin" >"$log" 2>&1 &

for _ in $(seq 1 60); do
  if curl -fsS -m 2 "http://localhost:${port}/health" >/dev/null 2>&1; then
    echo "isolated dev server ready: http://localhost:${port} (database ${db_name}, log ${log})"
    exit 0
  fi
  sleep 0.5
done

echo "isolated dev server did not become healthy on :${port}; see ${log}" >&2
tail -20 "$log" >&2 || true
exit 1
