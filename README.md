# Agent-ready Marketplace

A marketplace designed so that people and AI agents share one set of business logic. It is the capstone of an 8-week learning plan ([ROADMAP.md](ROADMAP.md), in Thai).

**Status:** the Product Catalog REST API (Go + PostgreSQL) and a React web UI (product list and detail, register, log in, log out, cart) work. Login uses a session cookie. `agent/` (Python) turns a shopping request into a validated search plan, and answers questions by calling read-only catalog tools; it has not been run against the real Claude API. An MCP server (catalog and cart tools, agent token with scopes, loopback only) can run next to the REST API. Checkout, multi-step agents and payment are not built yet.

> ⚠️ Any registered user can create products, and there is no rate limiting. Use it on a development machine only; do not expose it to the internet.

## Architecture

```mermaid
flowchart LR
  C[HTTP client] --> H[internal/httpapi]
  M[MCP server - week 5] -.-> S
  H --> S[catalog.Service]
  S --> R{{catalog.Repository}}
  R --> MEM[MemoryRepository]
  R --> PG[internal/postgres] --> DB[(PostgreSQL 16)]
  H --> A[auth.Service]
  A --> AR{{auth.Repository}}
  AR --> AMEM[MemoryRepository]
  AR --> PG
  H --> CS[cart.Service]
  CS --> S
  CS --> CR{{cart.Repository}}
  CR --> CMEM[MemoryRepository]
  CR --> PG
```

## Quick start (no database)

Requires Go 1.25 or later.

```bash
cd api
go run ./cmd/api          # in-memory store: data is lost on exit
curl 'localhost:8080/products?in_stock=true'
```

## Run everything

Requires Docker, `psql`, Go, Node 22.22 or later and bash 4.3 or later (Git Bash on Windows; the macOS system bash is too old).

```bash
scripts/dev.sh    # database, API and web UI; then open http://localhost:5173
```

Ctrl+C stops the API and web UI. The database keeps running; stop it with `docker compose down` in `api/`.

Uses PostgreSQL on port 5433; set `DEV_DB_PORT` to change it. The script ignores `DB_PORT` and `DATABASE_URL`. There is only one database container: another port, or running from another checkout such as a git worktree, recreates it (data is kept). Run `npm ci` in `web/` after dependencies change.

## Run with PostgreSQL

Requires Docker, `psql` and bash (Git Bash on Windows).

```bash
cd api
docker compose up -d --wait db
export DATABASE_URL='postgres://marketplace:dev@127.0.0.1:5432/marketplace?sslmode=disable'
scripts/migrate.sh
psql "$DATABASE_URL" -f scripts/seed.sql
go run ./cmd/api -store postgres
```

If port 5432 is taken, run `DB_PORT=5433 docker compose up -d --wait db` and change the port in `DATABASE_URL` to match.

[api/.env.example](api/.env.example) lists these variables.

Server flags: `-addr` (default `:8080`), `-store memory|postgres`, `-docs` (default off).

## Web UI

Requires Node 22.22 or later. Start the API first, then:

```bash
cd web
npm install
npm run dev      # open the URL Vite prints
npm run lint
npm run format:check   # npm run format rewrites the files
npm test
npm run build
```

The dev server forwards `/api` to `http://localhost:8080`; set `API_URL` to use another address.

`/register` creates an account and `/login` logs in. The session token lives only in the `HttpOnly` cookie; the page never stores it. The `Secure` cookie on `http://localhost` was checked in Chrome 158 and Edge 158, not in Firefox or Safari. Do not set `changeOrigin` on the Vite proxy: the API's CSRF check can then reject requests from browsers that send no `Sec-Fetch-Site` header.

## Agent (Python)

Requires [uv](https://docs.astral.sh/uv/). The tests need no API key and make no calls.

```bash
cd agent
uv sync
uv run ruff format --check .
uv run ruff check .
uv run pytest
```

A real call is billed. Set `ANTHROPIC_API_KEY` in the environment (`.env` is not loaded), then:

```bash
uv run python -m marketplace_agent.cli "หาหูฟังไม่เกิน 2,000 บาท"
# needs the API running; MARKETPLACE_API_URL defaults to http://localhost:8080
uv run python -m marketplace_agent.ask "หาหูฟังไม่เกิน 2,000 บาท"
```

`AGENT_MODEL` (default `claude-opus-5-5`; `claude-haiku-5-5` is cheaper), `AGENT_EFFORT` and `AGENT_FALLBACKS=off` are optional.

### Free providers

`AGENT_PROVIDER` picks who runs the model: `anthropic` (default), `ollama` or `gemini`. Both free ones speak the OpenAI chat format; `openai_compat.py` translates to and from it, so the rest of `agent/` is unchanged.

- **Ollama** (local, no key): install it, run `ollama pull qwen3:8b`, then `AGENT_PROVIDER=ollama`. `OLLAMA_BASE_URL` defaults to `http://localhost:11434/v1`. Use a model that supports tools; small models call tools and write Thai less reliably.
- **Gemini** (free tier, rate limited): make a key at <https://aistudio.google.com/apikey>, then `AGENT_PROVIDER=gemini` and `GEMINI_API_KEY`. The default model is `gemini-3.5-flash-lite`; Google retires models quickly, so set `AGENT_MODEL` if you get a 404.

`AGENT_EFFORT` and `AGENT_FALLBACKS` do nothing for these two. Free tiers may use your prompts for training, so send no private text.

### Chat page (`/chat`)

`python -m marketplace_agent.server` streams answers as Server-Sent Events from `POST /chat`, for the web page. It listens only on loopback (`AGENT_ADDR`, default `127.0.0.1:8090`), needs a logged-in session (checked with the Go API's `GET /me`), and spends money on every question. The Vite dev server proxies `/agent` to it (`AGENT_URL` overrides the target). `scripts/dev.sh` does not start it.

Without a key, try the page with a scripted model: start the Go API, run `uv run python tests/manual_fake_server.py` in `agent/`, then `npm run dev` in `web/`. The tool calls and the login check are real; only the model is fake.

## MCP server (agent token required)

`go run ./cmd/api -mcp-addr 127.0.0.1:8081` (in `api/`) also serves MCP at `http://127.0.0.1:8081/mcp` (Streamable HTTP, stateless, spec 2026-07-28, Go SDK v1.9.1). Tools: `search_products`, `list_in_stock_products`, `get_product` (scope `products:read`), `view_cart` (`cart:read`), `set_cart_quantity` and `remove_from_cart` (`cart:write`). They call the same Services as REST, on the cart of the person who issued the token. Every request needs `Authorization: Bearer <agent token>`; because the token travels without TLS, only a loopback address is accepted.

A person issues a token while logged in (the token is shown once and lasts 30 days):

```bash
curl -X POST http://127.0.0.1:8080/agent-tokens -H 'Content-Type: application/json' \
  -H "Cookie: __Host-session=<your session cookie>" \
  -d '{"name":"my agent","scopes":["products:read","cart:read","cart:write"]}'
# revoke: DELETE /agent-tokens/{id}  (same cookie)

curl -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -H 'Authorization: Bearer <the token>' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}' http://127.0.0.1:8081/mcp
```

Existing databases need `scripts/migrate.sh` (migration 0005) before `-store postgres`. There is no web page for tokens yet. It has not been tried with MCP Inspector or a real host.

## API

The full contract is in [api/openapi.yaml](api/openapi.yaml).
With `-docs` (`scripts/dev.sh` sets it), Swagger UI is at <http://localhost:8080/docs>.
It loads its scripts from unpkg.com, so it needs internet access. Use it for development only.

| Method | Path | Purpose |
|---|---|---|
| GET | `/healthz` | Liveness check |
| GET | `/products` | Search: `q`, `in_stock`, `limit` (1–100, default 20), `cursor` |
| GET | `/products/{id}` | Get one product |
| POST | `/products` | Create a product (login required; the server assigns the ID) |
| POST | `/users` | Register (password of 15–128 characters) |
| POST | `/sessions` | Log in; sets the session cookie |
| DELETE | `/sessions/current` | Log out |
| GET | `/me` | The logged-in user |
| GET | `/cart` | The caller's cart (login required) |
| PUT | `/cart/items/{product_id}` | Set the quantity, 1–99 (login required) |
| DELETE | `/cart/items/{product_id}` | Remove a product (login required) |

```bash
body='{"email":"me@example.com","password":"a long enough password"}'
curl -H 'Content-Type: application/json' -d "$body" localhost:8080/users
curl -c jar.txt -H 'Content-Type: application/json' -d "$body" localhost:8080/sessions
curl -b jar.txt localhost:8080/me
curl -b jar.txt -H 'Content-Type: application/json' \
  -d '{"name":"Keyboard","price_satang":129000,"stock":3}' \
  localhost:8080/products
curl -b jar.txt -X PUT -H 'Content-Type: application/json' \
  -d '{"quantity":2}' localhost:8080/cart/items/p1
curl -b jar.txt localhost:8080/cart
```

`jar.txt` keeps the session cookie.

- Prices are integers in satang (`129000` = 1,290 baht).
- Errors use Problem Details (RFC 9457), except 404/405 for unknown routes, which are still plain text.
- For the next page, send `next_cursor` back as `cursor` with the same `q`, `in_stock` and `limit`.
- Git Bash on Windows can turn Thai text in `curl -d` into `????`. Send a UTF-8 file with `--data-binary @file.json`.

## Testing

```bash
cd api
go test ./...     # integration tests are skipped without TEST_DATABASE_URL
```

Lint, with the same version as CI:

```bash
go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...
```

With integration tests (the database name must end in `_test`, because the tests delete table data):

```bash
export TEST_DATABASE_URL='postgres://marketplace:dev@127.0.0.1:5432/marketplace_test?sslmode=disable'
DATABASE_URL="$TEST_DATABASE_URL" scripts/migrate.sh
go test -count=1 ./...
```

`scripts/verify.sh` runs gofmt, vet, `test -race` and the integration tests together. `-race` needs gcc. Without it (common on Windows), run the tests in Docker from PowerShell in the `api` folder:

```powershell
docker run --rm --network api_default -v go-mod:/go/pkg/mod -v go-build:/root/.cache/go-build -v "${PWD}:/src:ro" -w /src -e TEST_DATABASE_URL='postgres://marketplace:dev@db:5432/marketplace_test?sslmode=disable' golang:1.26 go test -race -count=1 ./...
```

## Key decisions and trade-offs

| Choice | Why | Cost |
|---|---|---|
| pgx with plain SQL, no ORM | Every query is visible | `Scan` code and migrations are written by hand |
| Keyset pagination | Does not slow down on deep pages; inserts do not cause repeated rows | No jumping to page N, no total count, ordered by ID only |
| Session cookie, not JWT | Logout takes effect at once; page scripts cannot read it | One database lookup per authenticated request |
| A cart reserves no stock | Abandoned carts cannot block sales | Checkout must check stock and price again |
| The model extracts, code converts money | Arithmetic is testable; model output is validated like a request body | The schema and the Pydantic model are kept in step by a test |
| Store chosen by flag | No silent fallback to memory | Must be set explicitly |

## More documents

- [CONTEXT.md](CONTEXT.md): vocabulary, domain rules and package boundaries
- [PROJECT_STATE.md](PROJECT_STATE.md): progress and known issues (in Thai)
- [lessons/](lessons/): the lessons in order (in Thai)
