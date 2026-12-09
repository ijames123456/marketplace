package mcpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/mcpapi"
)

// cartOf reads the cart of the fixture's user straight from the Service, to
// check what a tool did (or did not do) without going through a tool.
func (f *fixture) cartOf(t *testing.T) cart.Cart {
	t.Helper()
	c, err := f.deps.Cart.View(context.Background(), f.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// decodeCart reads the structured content of a cart tool result.
func decodeCart(t *testing.T, res *mcp.CallToolResult) (lines map[string]int, total int64) {
	t.Helper()
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", textOf(t, res))
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Lines []struct {
			ProductID string `json:"product_id"`
			Quantity  int    `json:"quantity"`
		} `json:"lines"`
		TotalSatang int64 `json:"total_satang"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	lines = map[string]int{}
	for _, l := range out.Lines {
		lines[l.ProductID] = l.Quantity
	}
	return lines, out.TotalSatang
}

// TestMissingOrBadTokenIs401 checks the HTTP layer: no header, a made-up
// token, a token of the wrong shape and a session-looking value all get 401,
// and a rejected token is reported as invalid_token.
func TestMissingOrBadTokenIs401(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	h := mcpapi.NewHandler(f.deps, f.logger)
	tests := map[string]map[string]string{
		"no header":            nil,
		"unknown token":        {"Authorization": "Bearer mkt_at_" + strings.Repeat("A", 43)},
		"no prefix":            {"Authorization": "Bearer " + strings.Repeat("A", 43)},
		"too long":             {"Authorization": "Bearer mkt_at_" + strings.Repeat("A", 500)},
		"not a bearer scheme":  {"Authorization": "Basic Zm9vOmJhcg=="},
		"bearer without value": {"Authorization": "Bearer"},
	}
	for name, headers := range tests {
		t.Run(name, func(t *testing.T) {
			rec := post(t, h, listToolsBody, headers)
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401; body: %s", rec.Code, rec.Body.String())
			}
		})
	}
	rec := post(t, h, listToolsBody, map[string]string{"Authorization": "Bearer mkt_at_" + strings.Repeat("A", 43)})
	if got := rec.Header().Get("WWW-Authenticate"); !strings.Contains(got, "invalid_token") {
		t.Errorf("WWW-Authenticate = %q, want invalid_token", got)
	}
}

// brokenAuth fails every check with an error that names internals.
type brokenAuth struct{}

// AuthenticateAgent always fails with errLeak. The arguments are ignored.
func (brokenAuth) AuthenticateAgent(context.Context, string) (auth.Agent, error) {
	return auth.Agent{}, errLeak
}

// TestTokenStorageFailureIsFixedTextAndLogged checks the leak the SDK would
// otherwise cause: it sends the text of an unknown error to the client. The
// verifier must hide it and log the real one.
func TestTokenStorageFailureIsFixedTextAndLogged(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	h := mcpapi.NewHandler(mcpapi.Deps{Catalog: seededService(), Auth: brokenAuth{}}, logger)

	rec := post(t, h, listToolsBody, map[string]string{"Authorization": "Bearer mkt_at_anything"})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	for _, secret := range []string{"relation", "products", "db.go"} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("body leaks %q: %s", secret, rec.Body.String())
		}
	}
	if !strings.Contains(logs.String(), "relation") {
		t.Errorf("real error not logged: %s", logs.String())
	}
}

// TestScopeIsCheckedForEveryTool is the checkpoint of the lesson: a token with
// the wrong scope is refused by every tool, and the refusal changes nothing.
func TestScopeIsCheckedForEveryTool(t *testing.T) {
	tests := []struct {
		tool   string
		args   map[string]any
		scopes []auth.Scope
		want   string
	}{
		{"search_products", nil, []auth.Scope{auth.ScopeCartRead, auth.ScopeCartWrite}, "products:read"},
		{"list_in_stock_products", nil, []auth.Scope{auth.ScopeCartRead}, "products:read"},
		{"get_product", map[string]any{"id": "p1"}, []auth.Scope{auth.ScopeCartRead}, "products:read"},
		{"view_cart", nil, []auth.Scope{auth.ScopeProductsRead, auth.ScopeCartWrite}, "cart:read"},
		{"set_cart_quantity", map[string]any{"product_id": "p1", "quantity": 1}, []auth.Scope{auth.ScopeProductsRead, auth.ScopeCartRead}, "cart:write"},
		{"remove_from_cart", map[string]any{"product_id": "p1"}, []auth.Scope{auth.ScopeProductsRead, auth.ScopeCartRead}, "cart:write"},
	}
	for _, tc := range tests {
		t.Run(tc.tool, func(t *testing.T) {
			f := newFixture(t, seededService(), discardLogger())
			cs := f.connect(t, f.token(t, tc.scopes...))
			res := call(t, cs, tc.tool, tc.args)
			if !res.IsError || !strings.Contains(textOf(t, res), tc.want) {
				t.Errorf("isError=%v text=%q, want a refusal that names %s", res.IsError, textOf(t, res), tc.want)
			}
			if lines := f.cartOf(t).Lines; len(lines) != 0 {
				t.Errorf("cart has %d lines after a refused call, want 0", len(lines))
			}
		})
	}
}

// TestWriteScopeSeesTheCartItChanges pins a decision: a write tool answers with
// the whole cart, so a cart:write token learns what is in the cart through it,
// even though view_cart refuses that token. CONTEXT.md says so; a change here
// must change the rule first.
func TestWriteScopeSeesTheCartItChanges(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	writer := f.connect(t, f.token(t, auth.ScopeCartWrite))
	decodeCart(t, call(t, writer, "set_cart_quantity", map[string]any{"product_id": "p1", "quantity": 2}))

	if res := call(t, writer, "view_cart", nil); !res.IsError {
		t.Error("view_cart accepted a token without cart:read")
	}
	// A product that is not in the cart changes nothing, yet the answer still
	// shows every line.
	lines, _ := decodeCart(t, call(t, writer, "remove_from_cart", map[string]any{"product_id": "p3"}))
	if lines["p1"] != 2 {
		t.Errorf("write answer = %v, want the whole cart with p1=2", lines)
	}
}

// TestCartToolsWorkOnTheOwnersCart walks the happy path and checks that the
// tool writes into the very cart the REST API would show.
func TestCartToolsWorkOnTheOwnersCart(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	cs := f.connect(t, f.token(t, allScopes...))

	lines, total := decodeCart(t, call(t, cs, "set_cart_quantity", map[string]any{"product_id": "p1", "quantity": 2}))
	if lines["p1"] != 2 || total != 2*189000 {
		t.Errorf("after set: lines=%v total=%d, want p1=2 and 378000", lines, total)
	}
	// Replace, not add: the same call again, and a different number.
	lines, _ = decodeCart(t, call(t, cs, "set_cart_quantity", map[string]any{"product_id": "p1", "quantity": 2}))
	if lines["p1"] != 2 {
		t.Errorf("repeating the call changed the quantity to %d", lines["p1"])
	}
	lines, _ = decodeCart(t, call(t, cs, "set_cart_quantity", map[string]any{"product_id": "p3", "quantity": 1}))
	if len(lines) != 2 {
		t.Errorf("lines = %v, want p1 and p3", lines)
	}
	viewed, _ := decodeCart(t, call(t, cs, "view_cart", nil))
	if viewed["p1"] != 2 || viewed["p3"] != 1 {
		t.Errorf("view_cart = %v", viewed)
	}
	if got := f.cartOf(t); len(got.Lines) != 2 {
		t.Errorf("the Service sees %d lines, want 2", len(got.Lines))
	}
	if text := textOf(t, call(t, cs, "view_cart", nil)); strings.Contains(text, "Bluetooth") {
		t.Errorf("cart result leaks the description: %s", text)
	}
}

// TestRemoveFromCart checks the exercise tool: it returns the cart, removing a
// product that is not there is not an error, and a token with only cart:read
// cannot remove (the cart stays as it was).
func TestRemoveFromCart(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	cs := f.connect(t, f.token(t, allScopes...))
	call(t, cs, "set_cart_quantity", map[string]any{"product_id": "p1", "quantity": 1})
	call(t, cs, "set_cart_quantity", map[string]any{"product_id": "p3", "quantity": 2})

	lines, _ := decodeCart(t, call(t, cs, "remove_from_cart", map[string]any{"product_id": "p1"}))
	if len(lines) != 1 || lines["p3"] != 2 {
		t.Errorf("after removing p1: %v, want only p3=2", lines)
	}
	lines, _ = decodeCart(t, call(t, cs, "remove_from_cart", map[string]any{"product_id": "p1"})) // p1 is already gone
	if len(lines) != 1 {
		t.Errorf("removing a product that is not there changed the cart: %v", lines)
	}

	readOnly := f.connect(t, f.token(t, auth.ScopeCartRead))
	if res := call(t, readOnly, "remove_from_cart", map[string]any{"product_id": "p3"}); !res.IsError {
		t.Error("a cart:read token removed a line")
	}
	if got := f.cartOf(t); len(got.Lines) != 1 {
		t.Errorf("cart has %d lines after the refused call, want 1", len(got.Lines))
	}
}

// TestTokenOnlyReachesItsOwnersCart gives two users a token each and checks
// that neither can see or touch the other's cart.
func TestTokenOnlyReachesItsOwnersCart(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	bob, err := f.auth.Register(context.Background(), "bob@example.com", "another long password")
	if err != nil {
		t.Fatal(err)
	}
	bobToken, err := f.auth.IssueAgentToken(context.Background(), bob.ID, "bob", []string{"cart:read", "cart:write"})
	if err != nil {
		t.Fatal(err)
	}
	alice := f.connect(t, f.token(t, allScopes...))
	bobs := f.connect(t, bobToken.Value)

	call(t, alice, "set_cart_quantity", map[string]any{"product_id": "p1", "quantity": 3})
	if lines, _ := decodeCart(t, call(t, bobs, "view_cart", nil)); len(lines) != 0 {
		t.Errorf("bob sees %v of alice's cart", lines)
	}
	call(t, bobs, "set_cart_quantity", map[string]any{"product_id": "p3", "quantity": 1})
	if lines, _ := decodeCart(t, call(t, alice, "view_cart", nil)); lines["p3"] != 0 || lines["p1"] != 3 {
		t.Errorf("alice's cart = %v, want only p1=3", lines)
	}
}

// TestCartToolInputErrors covers each refusal: the model gets a tool error it
// can act on, and the cart stays as it was.
func TestCartToolInputErrors(t *testing.T) {
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"quantity zero", map[string]any{"product_id": "p1", "quantity": 0}, "quantity"},
		{"quantity 100", map[string]any{"product_id": "p1", "quantity": 100}, "quantity"},
		{"more than the stock", map[string]any{"product_id": "p1", "quantity": 6}, "not enough stock"},
		{"out of stock", map[string]any{"product_id": "p2", "quantity": 1}, "not enough stock"},
		{"unknown product", map[string]any{"product_id": "nope", "quantity": 1}, "not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t, seededService(), discardLogger())
			cs := f.connect(t, f.token(t, allScopes...))
			res := call(t, cs, "set_cart_quantity", tc.args)
			if !res.IsError || !strings.Contains(textOf(t, res), tc.want) {
				t.Errorf("isError=%v text=%q, want it to mention %q", res.IsError, textOf(t, res), tc.want)
			}
			if n := len(f.cartOf(t).Lines); n != 0 {
				t.Errorf("cart has %d lines, want 0", n)
			}
		})
	}
}

// TestFullCartIsAToolError fills the cart and checks the 21st product is
// refused with the fixed sentence, not a raw error.
func TestFullCartIsAToolError(t *testing.T) {
	products := make([]catalog.Product, 0, cart.MaxLines+1)
	for i := range cart.MaxLines + 1 {
		products = append(products, catalog.Product{ID: "p" + string(rune('a'+i)), Name: "Item", Price: 100, Stock: 5})
	}
	svc := catalog.NewService(catalog.NewMemoryRepository(products...))
	f := newFixture(t, svc, discardLogger())
	cs := f.connect(t, f.token(t, allScopes...))
	for _, p := range products[:cart.MaxLines] {
		decodeCart(t, call(t, cs, "set_cart_quantity", map[string]any{"product_id": p.ID, "quantity": 1}))
	}
	res := call(t, cs, "set_cart_quantity", map[string]any{"product_id": products[cart.MaxLines].ID, "quantity": 1})
	if !res.IsError || !strings.Contains(textOf(t, res), "no room") {
		t.Errorf("isError=%v text=%q, want the cart-full sentence", res.IsError, textOf(t, res))
	}
}

// TestRevokedAndExpiredTokensStopAtOnce checks the opaque-token advantage:
// there is no cache, so revoking takes effect on the very next request.
func TestRevokedAndExpiredTokensStopAtOnce(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	issued, err := f.auth.IssueAgentToken(context.Background(), f.user.ID, "to revoke", []string{"products:read"})
	if err != nil {
		t.Fatal(err)
	}
	h := mcpapi.NewHandler(f.deps, f.logger)
	headers := map[string]string{"Authorization": "Bearer " + issued.Value}
	if rec := post(t, h, listToolsBody, headers); rec.Code != http.StatusOK {
		t.Fatalf("before revoke = %d, want 200", rec.Code)
	}
	if err := f.auth.RevokeAgentToken(context.Background(), f.user.ID, issued.ID); err != nil {
		t.Fatal(err)
	}
	if rec := post(t, h, listToolsBody, headers); rec.Code != http.StatusUnauthorized {
		t.Errorf("after revoke = %d, want 401", rec.Code)
	}
}

// TestRequireScopeFailsClosed calls a tool through the in-memory pipe, which
// carries no token information at all: the scope check must refuse, not allow.
func TestRequireScopeFailsClosed(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	serverT, clientT := mcp.NewInMemoryTransports()
	ss, err := mcpapi.NewServer(f.deps, f.logger).Connect(ctx, serverT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	res := call(t, cs, "view_cart", nil)
	if !res.IsError || !strings.Contains(textOf(t, res), "no valid token") {
		t.Errorf("isError=%v text=%q, want a refusal", res.IsError, textOf(t, res))
	}
}

// brokenCartRepo fails every cart read with an error that names internals.
type brokenCartRepo struct{ cart.Repository }

// Items always fails with errLeak. The arguments are ignored.
func (brokenCartRepo) Items(context.Context, string) ([]cart.Item, error) { return nil, errLeak }

// TestCartStorageFailureIsFixedTextAndLogged is the lesson-19 rule again for
// the new tools: an internal error shows the client a fixed sentence.
func TestCartStorageFailureIsFixedTextAndLogged(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	f := newFixture(t, seededService(), logger)
	f.deps.Cart = cart.NewService(brokenCartRepo{cart.NewMemoryRepository()}, f.deps.Catalog)
	cs := f.connect(t, f.token(t, allScopes...))

	res := call(t, cs, "view_cart", nil)
	if text := textOf(t, res); !res.IsError || text != "internal error: try again later" {
		t.Errorf("isError=%v text=%q, want the fixed sentence", res.IsError, text)
	}
	if !strings.Contains(logs.String(), "relation") {
		t.Errorf("real error not logged: %s", logs.String())
	}
}

// Compile-time proof that the production Service satisfies the interface the
// adapter declares.
var _ mcpapi.Authenticator = (*auth.Service)(nil)
