#!/usr/bin/env bash
# Starts everything for local development: database, API and web UI.
# Ctrl+C stops the API and the web UI; the database container keeps running.
#
#   scripts/dev.sh                      # PostgreSQL on port 5433
#   DEV_DB_PORT=5434 scripts/dev.sh     # another port
#
# There is one database container (api-db-1). Another port, or another checkout
# such as a git worktree, makes compose recreate it; the data is kept.
#
# Needs Docker, psql, Go, Node and bash 4.3 or later (Git Bash on Windows).
set -euo pipefail

# Fail before touching the database, not at "wait -n" on the last line.
(( BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] >= 403 )) || { echo "dev.sh needs bash 4.3 or later" >&2; exit 1; }

root="$(cd "$(dirname "$0")/.." && pwd)"
# This script writes migrations and seed data, so it never takes DB_PORT or
# DATABASE_URL from the shell: after "source api/.env" they may point at another
# database, and a changed DB_PORT makes compose recreate the container.
# 5433, not 5432: on the learner's machine 5432 belongs to another project.
export DB_PORT="${DEV_DB_PORT:-5433}"
export DATABASE_URL="postgres://marketplace:dev@127.0.0.1:$DB_PORT/marketplace?sslmode=disable"
# Loopback only: the API has no auth yet. 127.0.0.1 rather than "localhost",
# which Node may resolve to ::1.
api_addr="127.0.0.1:8080"
export API_URL="http://$api_addr"

bin=""
api_pid=""
web_pid=""
# Stops both servers and removes the build, however the script ends.
cleanup() {
  # A second signal (Ctrl+C twice) must not abort the cleanup halfway.
  trap '' INT TERM
  kill $api_pid $web_pid 2>/dev/null || true
  wait 2>/dev/null || true
  [[ -z "$bin" ]] || rm -rf "$bin"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

cd "$root/api"
docker compose up -d --wait db
scripts/migrate.sh
psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 -f scripts/seed.sql

# Build first instead of "go run": go run starts the server as a child process,
# which can survive when the script is stopped and keep port 8080 busy.
# Inside the repository, because /tmp may be mounted noexec.
bin="$(mktemp -d "$root/.dev.XXXXXX")"
exe="$bin/api$(go env GOEXE)"
go build -o "$exe" ./cmd/api

"$exe" -store postgres -addr "$api_addr" -docs &
api_pid=$!

cd "$root/web"
[[ -d node_modules ]] || npm ci
# node directly, not "npm run dev", for the same child-process reason.
# --strictPort: fail instead of silently moving to another port.
node node_modules/vite/bin/vite.js --strictPort &
web_pid=$!

# If either server dies (for example, its port is taken), stop the other too.
wait -n
