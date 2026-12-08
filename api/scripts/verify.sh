#!/usr/bin/env bash
# One command that answers: "does everything work on THIS machine?"
#
#   scripts/verify.sh                                  # code checks only
#   DATABASE_URL=... TEST_DATABASE_URL=... scripts/verify.sh   # + database checks
#
# It never hides a skipped stage: the summary says what ran and what did not.
set -u
cd "$(dirname "$0")/.."

results=()
failed=0
record() { results+=("$1|$2"); [ "$2" = "FAIL" ] && failed=1; }
step() { printf '\n== %s\n' "$1"; }

step "gofmt"
unformatted=$(gofmt -l .)
if [ -z "$unformatted" ]; then echo ok; record gofmt PASS
else echo "needs formatting (run gofmt -w .):"; echo "$unformatted"; record gofmt FAIL; fi

# The postgres package and cmd/api import pgx. Without it they cannot build.
if grep -q 'github.com/jackc/pgx/v5' go.mod && [ -f go.sum ]; then
  pkgs="./..."; have_pgx=yes
else
  pkgs="./internal/catalog/... ./internal/httpapi/..."; have_pgx=no
  echo
  echo "NOTE: pgx is not in go.mod yet, so ./internal/postgres and ./cmd/api are NOT checked."
  echo "      Run:  go get github.com/jackc/pgx/v5 && go mod tidy   (needs network; pgx needs Go >= 1.25)"
fi

step "go vet $pkgs"
# shellcheck disable=SC2086
if go vet $pkgs; then record "go vet" PASS; else record "go vet" FAIL; fi

step "go test -race $pkgs"
# shellcheck disable=SC2086
if go test -race -count=1 $pkgs; then record "go test -race" PASS; else record "go test -race" FAIL; fi

step "database"
if [ "$have_pgx" = no ]; then
  echo "skipped: needs pgx (see NOTE above)"; record "database checks" SKIP
elif [ -z "${DATABASE_URL:-}" ] || [ -z "${TEST_DATABASE_URL:-}" ]; then
  echo "skipped: set DATABASE_URL and TEST_DATABASE_URL (see lesson 3, section 5.1)"; record "database checks" SKIP
else
  if scripts/migrate.sh && DATABASE_URL="$TEST_DATABASE_URL" scripts/migrate.sh; then
    out=$(go test -race -count=1 -v ./internal/postgres/ 2>&1); code=$?
    echo "$out" | tail -25
    if [ $code -ne 0 ]; then record "postgres integration tests" FAIL
    elif echo "$out" | grep -q -- '--- SKIP'; then
      echo "the tests were SKIPPED, not run: TEST_DATABASE_URL did not reach them"; record "postgres integration tests" SKIP
    else record "postgres integration tests" PASS; fi
  else record "migrations" FAIL; fi
fi

printf '\n== summary\n'
for r in "${results[@]}"; do printf '  %-30s %s\n' "${r%%|*}" "${r##*|}"; done
if [ $failed -ne 0 ]; then echo "RESULT: FAILED"; exit 1; fi
echo "RESULT: no failures (SKIP means NOT verified)"
