#!/usr/bin/env bash
# Starts everything for local development: database, API and web UI.
# Ctrl+C stops the API and the web UI; the database container keeps running.
#
#   scripts/dev.sh                 # PostgreSQL on port 5433
#   DB_PORT=5432 scripts/dev.sh    # another port
#
# Needs Docker, psql, Go, Node and bash (Git Bash on Windows).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
# 5433, not 5432: on the learner's machine 5432 belongs to another project.
export DB_PORT="${DB_PORT:-5433}"
export DATABASE_URL="${DATABASE_URL:-postgres://marketplace:dev@127.0.0.1:$DB_PORT/marketplace?sslmode=disable}"

cd "$root/api"
docker compose up -d --wait db
scripts/migrate.sh
psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -f scripts/seed.sql

# Build first instead of "go run": go run starts the server as a child process,
# which can survive when the script is stopped and keep port 8080 busy.
bin="$(mktemp -d)"
go build -o "$bin/api.exe" ./cmd/api

api_pid=""
web_pid=""
# Stops both servers, however the script ends.
cleanup() {
  kill $api_pid $web_pid 2>/dev/null || true
  wait 2>/dev/null || true
  rm -rf "$bin"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

"$bin/api.exe" -store postgres &
api_pid=$!

cd "$root/web"
[[ -d node_modules ]] || npm ci
# node directly, not "npm run dev", for the same child-process reason.
node node_modules/vite/bin/vite.js &
web_pid=$!

# If either server dies (for example, its port is taken), stop the other too.
wait -n
