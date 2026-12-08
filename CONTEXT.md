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
| **Repository** | Storage interface, declared by its user (`catalog`) |
| **Page / cursor** | One page of search results / an opaque bookmark for the next page |
| **Problem** | The RFC 9457 error format |

Cart, Order, Payment, Approval and Agent Token are not in the code yet. Define them when work on them starts.

## Domain rules
- Name must not be blank and is at most 200 characters; Description at most 2000; search query at most 100 (characters, not bytes).
- Price > 0; Stock ≥ 0; no maximum is defined yet.
- The server assigns IDs (`p_` + 128 random bits). Clients cannot choose them.
- `Save` is an upsert.
- Reserving stock is one atomic step in the Repository (never `Get` then `Save`); a failed reservation changes nothing.
- Search results are ordered by ID. The `in_stock` filter is applied before the limit.
- Search is case-insensitive over name and description. `%`, `_` and `\` are ordinary characters.

## Layer boundaries

| Package (under `api/`) | Owns | Must not |
|---|---|---|
| `internal/catalog` | Domain, validation, use cases | Know about HTTP or the database |
| `internal/httpapi` | HTTP ↔ Service translation, error → status | Hold business rules |
| `internal/postgres` | SQL, and mapping driver errors to domain errors | Expose pgx types to Service or handlers |
| `cmd/api` | Wiring, timeouts, graceful shutdown | |

A new adapter (such as MCP) calls the Service, never the Repository or the database directly.

## Planned direction (not built)
- Humans use a session cookie; agents use a scoped token (awaiting approval).
- The MCP server is written in Go (awaiting approval).
- Payment uses a sandbox only; never real money.
- The LLM provider is not chosen yet.

Decisions and their status are logged in [PROJECT_STATE.md](PROJECT_STATE.md).
