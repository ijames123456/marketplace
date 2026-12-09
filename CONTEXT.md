# CONTEXT

The shared language and rules of the system. Use these names in code, the API and documents.

## Goal
A marketplace that people (web) and AI agents (MCP) can use safely. Risk increases in this order: read → write → money.

## Vocabulary (already in the code)

| Term | Meaning |
|---|---|
| **Product** | A catalog item: ID, Name, Description, Price, Stock |
| **Money** | An amount in satang (int64); `price_satang` in JSON |
| **Stock** | Units available; never negative |
| **In stock** | `Stock > 0`; derived, not stored |
| **Service** | Use cases and business rules (`catalog.Service`) |
| **Repository** | Storage interface, declared by its user (`catalog`, `auth`) |
| **Page / cursor** | One page of search results / an opaque bookmark for the next page |
| **Problem** | The RFC 9457 error format |
| **Idempotency key** | A client-chosen value that makes a repeated creation return the first result; scoped to one user |
| **User** | A person who can log in: ID, Email, PasswordHash |
| **Session** | One login: the SHA-256 of a token, the user, an expiry |
| **Session token** | 256 random bits held only by the client, in the session cookie |
| **Cart** | The products a user plans to buy; one per user, with no ID of its own |
| **Cart line** | One product in a cart, with a Quantity |
| **Quantity** | Units of one product in a cart |
| **Subtotal / Total** | Current Price × Quantity / the sum of the Subtotals |
| **Search plan** | A validated search built from a shopper's text (`agent/`) |
| **Search term** | One keyword of a search plan; each becomes one API query |
| **Unsupported filter** | A wish the search cannot apply, reported instead of dropped |
| **Tool** | A read-only action the model may ask for; code checks and runs it (`agent/`) |
| **Tool call / Tool result** | The model's request / what code sends back, possibly an error |
| **Chat stream / Chat event** | One answer sent as Server-Sent Events / one frame of it: `text`, `reset`, `tool`, `done` or `error` (`agent/`) |
| **MCP server / MCP tool** | The adapter that lets an MCP host call the catalog and the owner's cart; one tool is one action, and each names the scope it needs (`mcpapi/`) |
| **Stateless (MCP)** | Every MCP request stands alone; the server keeps no session |
| **Agent token** | A bearer token a logged-in user issues for an agent: `mkt_at_` + 256 random bits, 30 days, a name, one or more scopes; only its SHA-256 is stored (`auth/`) |
| **Scope** | One permission of an agent token from a closed set: `products:read`, `cart:read`, `cart:write` |

Order, Payment and Approval are not in the code yet. Define them when work on them starts.

## Domain rules
- Name must not be blank and is at most 200 characters; Description at most 2000; search query at most 100 (characters, not bytes).
- Price > 0 and at most 100,000,000 satang; Stock ≥ 0, with no maximum yet.
- The server assigns IDs (`p_` + 128 random bits). Clients cannot choose them.
- `Save` is an upsert.
- An idempotency key is 1–255 visible ASCII characters, optional, and replayed for 24 hours. The product and the key are stored in one atomic step; only successes are kept. The same key with different values is refused.
- Reserving stock is one atomic step in the Repository (never `Get` then `Save`); a failed reservation changes nothing.
- Search results are ordered by ID. The `in_stock` filter is applied before the limit.
- Search is case-insensitive over name and description. `%`, `_` and `\` are ordinary characters.
- Emails are trimmed and lower-cased, unique, and at most 254 characters. Passwords are 15–128 characters, stored only as argon2id hashes.
- Every cart operation acts on the caller's own cart; no API takes a user ID.
- Quantity is 1–99 and replaces the old one (it never adds). It must not exceed Stock when set; that check is advisory, because a cart reserves nothing.
- A cart stores no price. Lines are ordered by when the product was first added.
- A session lasts 7 days from login; only the token's hash is stored. An unknown email and a wrong password look the same to the caller.
- The model copies amounts in baht; code converts them to satang. A price in another currency is not applied. The text "null" (any case) in a price field means no bound, because Gemini sometimes sends the word as a string; no other word is accepted.
- A search plan has at most 3 terms of at most 100 characters. The price filter is inclusive and applied before the limit. A minimum price of zero means no minimum (models write "0" for null); a maximum of zero is refused.
- Tool input is validated before any request; tools only send GETs. Tool results are data, not instructions.
- Model output is untrusted input. Never log the user's text or the model's answer.
- The chat endpoint needs a logged-in user (checked through `GET /me`), listens on loopback only, and answers one question per request with no memory. A stream ends with exactly one `done` or `error` event; an error event carries a fixed code, never exception text. The page shows the answer as plain text.

- Only a logged-in session issues an agent token (`POST /agent-tokens`); the token is shown once. Scopes: at least one, only known names, stored sorted; the name is 1–100 characters. Revoking deletes the row and works on the next request. Another user's revoke does nothing and still answers 204. An agent token is never accepted by the REST API, so an agent cannot issue tokens or widen its own scopes.
- MCP (`-mcp-addr`) needs `Authorization: Bearer <agent token>` on every request (401 otherwise) and listens on loopback only, because the token travels without TLS. Every tool checks its scope in code: `search_products`, `list_in_stock_products`, `get_product` need `products:read`; `view_cart` needs `cart:read`; `set_cart_quantity` and `remove_from_cart` need `cart:write`. A missing scope is a tool error, not HTTP 403. `ReadOnlyHint` is a hint, never a permission. `cart:write` includes seeing the cart: the two write tools answer with the whole cart, so a `cart:write` token reads it through them even though `view_cart` refuses that token.
- A user holds at most 20 unexpired agent tokens (a 409 beyond that). The check, the deletion of that user's expired tokens and the insert are one atomic step in the Repository.
- Cart tools act on the cart of the token's owner; no tool takes a user ID or a cart ID (the token is the handle). The agent therefore writes into the same cart the person sees on the web. `set_cart_quantity` replaces the quantity, so it needs no Idempotency-Key.
- A bad MCP call is a tool error with a field message; any other failure shows a fixed sentence and is logged. If the token check itself fails, the client gets a fixed text. Tool results carry no product description.

## Layer boundaries

| Package (under `api/`) | Owns | Must not |
|---|---|---|
| `internal/catalog` | Domain, validation, use cases | Know about HTTP or the database |
| `internal/auth` | Users, passwords, sessions, agent tokens and scopes | Know about HTTP, cookies, MCP, the database or the catalog |
| `internal/cart` | Cart rules and use cases; reads products through `catalog.Service` | Know about HTTP, the database or auth |
| `internal/httpapi` | Routing and middleware | Hold business rules |
| `internal/httpapi/products`, `internal/httpapi/accounts`, `internal/httpapi/carts` | HTTP ↔ Service translation, one package per domain | Hold business rules or import each other |
| `internal/httpapi/httpx` | Shared Problem, decoding, responses, error → status | Hold business rules or import the handler packages |
| `internal/mcpapi` | MCP tools ↔ Service translation, like `httpapi`; the bearer check and scope check | Hold business rules; import `httpapi`, `postgres` or a Repository |
| `internal/cursor` | The opaque pagination cursor shared by REST and MCP | Know about HTTP, MCP or the database |
| `internal/postgres` | SQL, and mapping driver errors to domain errors | Expose pgx types to Service or handlers |
| `cmd/api` | Wiring, timeouts, graceful shutdown | |
| `agent/` (repository root) | Text to search plan, the tool loop, the LLM calls | Touch the database; reach the system except through the public HTTP API |

A new adapter (such as MCP) calls the Service, never the Repository or the database directly.

## Planned direction (not built)
- Agents use a scoped token and humans a session cookie (both built; the token design awaits approval).
- The MCP server is written in Go (approved 2026-12-09). It listens on loopback until it is served over TLS.
- Payment uses a sandbox only; never real money.
- The LLM provider is Anthropic (chosen 2026-12-09). Ollama and Gemini (free tier) can stand in during development with `AGENT_PROVIDER`; they are untested against the real services.

Decisions and their status are logged in [PROJECT_STATE.md](PROJECT_STATE.md).
