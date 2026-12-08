#!/usr/bin/env bash
# Applies migrations/*.sql in filename order, exactly once each.
#
#   DATABASE_URL=postgres://user:pass@host:5432/db?sslmode=disable scripts/migrate.sh
#
# A deliberately small tool so you can see what a migration runner does.
# Before production (Week 8) consider golang-migrate or goose: they add
# locking against concurrent runs, down-migrations and a Go API.
set -euo pipefail

: "${DATABASE_URL:?set DATABASE_URL, e.g. postgres://marketplace:dev@127.0.0.1:5432/marketplace?sslmode=disable}"
dir="$(cd "$(dirname "$0")/../migrations" && pwd)"

# -X ignore ~/.psqlrc, -q quiet, ON_ERROR_STOP: first error aborts with exit code 3.
# PGOPTIONS hides harmless NOTICEs such as "relation already exists, skipping".
run() { PGOPTIONS="-c client_min_messages=warning" psql "$DATABASE_URL" -X -q -v ON_ERROR_STOP=1 "$@"; }

run -c "CREATE TABLE IF NOT EXISTS schema_migrations (
          version    TEXT        PRIMARY KEY,
          applied_at TIMESTAMPTZ NOT NULL DEFAULT now())"

applied=0
for file in "$dir"/*.sql; do
  version="$(basename "$file" .sql)"
  # The version is pasted into SQL below, so accept only a strict filename shape.
  [[ "$version" =~ ^[0-9]{4}_[a-z0-9_]+$ ]] || { echo "bad migration name: $version" >&2; exit 2; }

  if [[ "$(run -Atc "SELECT 1 FROM schema_migrations WHERE version = '$version'")" == "1" ]]; then
    continue
  fi

  echo "applying $version"
  # The migration and its bookkeeping row commit together or not at all.
  {
    echo "BEGIN;"
    cat "$file"
    echo
    echo "INSERT INTO schema_migrations (version) VALUES ('$version');"
    echo "COMMIT;"
  } | run
  applied=$((applied + 1))
done

echo "done: $applied migration(s) applied"
