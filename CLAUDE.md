# CLAUDE.md

This is a **learning project**: the learner knows Vue and is learning Go and React through the capstone in `api/` (Go) and `web/` (React).

@CONTEXT.md

## Starting work
- Read `PROJECT_STATE.md` first. The overall plan is in `ROADMAP.md`.
- When work changes the status, update `PROJECT_STATE.md`.

## How to work
- Reply to the learner and write lessons in Thai. Code and comments in `api/` are in English.
- README.md, CONTEXT.md and CLAUDE.md are written in English.
- **Do not put solutions to the learner's exercises in `api/` or `web/`** (listed under "In Progress" in PROJECT_STATE) unless the learner asks.
- Code comments explain "why" for teaching purposes; keep that style.
- Report faithfully: separate what was run, what was not run, and what was skipped.

## Commands (in `api/`)
- Checks: `gofmt -l .` · `go vet ./...` · `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...` (version as in CI; an installed `golangci-lint` may be older) · `go test -count=1 ./...`
- Integration tests need `TEST_DATABASE_URL`; otherwise they are skipped.
- On this machine (Windows):
  - No gcc: run `-race` in the `golang:1.26` image (command in README).
  - Port 5432 belongs to another project. **Do not stop that container**; use `DB_PORT=5433`.
  - Run `scripts/*.sh` with Git Bash, not the WSL `bash`.

## Commands (in `web/`)
- `npm run lint` · `npm run format:check` (`npm run format` fixes) · `npm test` · `npm run build` (includes the type check)

## Code rules
- A change in API behaviour must also update `openapi.yaml` (`internal/httpapi/contract_test.go` checks responses only).
- Every Repository must pass `internal/catalog/repotest`.
- SQL uses `$n` placeholders only; never build it from input.
- Migrations are forward-only: never edit an applied file, add a new one.
- Integration tests delete data: use only a database whose name ends in `_test`.
- Never log the DSN or query strings; never send internal error text to clients.
- Every function has a doc comment that describes its arguments and return values (Go: a doc comment starting with the function name; TypeScript: JSDoc). Other comments still explain "why".
- Do not nest code: extract nested logic into separate functions.

## SonarQube rules (in `web/`)
`npm run lint` does not report these; only SonarQube in the editor does. Follow them when writing code.
- Component props are read-only: `Readonly<Props>`.
- A context `value` that is an object keeps its identity between renders: `useMemo`, with `useCallback` for its functions.
- Use `<output className="block …">`, not `role="status"`.
- A fixed list used only for membership checks is a `Set` with `has()`.
- Type form submit events as `SubmitEvent<HTMLFormElement>`, not the deprecated `FormEvent`.
- No `void` to discard a return value (use a block body). `void` on a promise nobody awaits is fine.
- Do not pass a possible plain object to `String()`, unless only primitives or Errors can arrive (then suppress it).
- URLs use `https://`, dummy base URLs in tests included.
- Suppress only when the fix would be wrong or the warning cannot apply: `NOSONAR <rule id>: reason` on the line Sonar reports (example: `role="list"`, which Safari needs).
