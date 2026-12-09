package mcpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/mcpapi"
)

// discardLogger returns a logger that drops everything.
func discardLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// seededService returns a Service over three products (ids p1..p3; only p2 is
// out of stock) and the memory repository behind it.
func seededService() *catalog.Service {
	return catalog.NewService(catalog.NewMemoryRepository(
		catalog.Product{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth", Price: 189000, Stock: 5},
		catalog.Product{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
		catalog.Product{ID: "p3", Name: "USB-C Charger", Description: "65W", Price: 99000, Stock: 12},
	))
}

// allScopes is what connect grants: the tests that are not about scopes.
var allScopes = []auth.Scope{auth.ScopeProductsRead, auth.ScopeCartRead, auth.ScopeCartWrite}

// fixture is a complete adapter over memory stores: the Services, one user and
// a logger. Tests that need only a client use connect.
type fixture struct {
	deps   mcpapi.Deps
	auth   *auth.Service
	user   auth.User
	logger *slog.Logger
}

// newFixture builds the Services over svc and registers one user, or stops t.
// The cart reads products through svc, as in production.
func newFixture(t *testing.T, svc *catalog.Service, logger *slog.Logger) *fixture {
	t.Helper()
	authSvc, err := auth.NewService(auth.NewMemoryRepository(), auth.HashParams{Memory: 64, Time: 1, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	u, err := authSvc.Register(context.Background(), "agent-owner@example.com", "a password of 15+ chars")
	if err != nil {
		t.Fatal(err)
	}
	deps := mcpapi.Deps{Catalog: svc, Cart: cart.NewService(cart.NewMemoryRepository(), svc), Auth: authSvc}
	return &fixture{deps: deps, auth: authSvc, user: u, logger: logger}
}

// token issues an agent token with the given scopes for the fixture's user and
// returns its value, or stops t.
func (f *fixture) token(t *testing.T, scopes ...auth.Scope) string {
	t.Helper()
	names := make([]string, len(scopes))
	for i, s := range scopes {
		names[i] = string(s)
	}
	issued, err := f.auth.IssueAgentToken(context.Background(), f.user.ID, "test", names)
	if err != nil {
		t.Fatal(err)
	}
	return issued.Value
}

// bearer adds an Authorization header to every request it sends.
type bearer struct{ token string }

// RoundTrip sends a copy of req with the header set. req is not modified.
func (b bearer) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(req)
}

// connect starts the real HTTP handler of the fixture and returns a client
// session that sends token with every request. The in-memory pipe of lesson 19
// cannot be used any more: it carries no token, and the scope check needs one.
// It closes everything when t ends.
func (f *fixture) connect(t *testing.T, token string) *mcp.ClientSession {
	t.Helper()
	srv := httptest.NewServer(mcpapi.NewHandler(f.deps, f.logger))
	t.Cleanup(srv.Close)
	transport := &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: &http.Client{Transport: bearer{token}}}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(context.Background(), transport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// connect returns a session whose token holds every scope, over svc.
func connect(t *testing.T, svc *catalog.Service, logger *slog.Logger) *mcp.ClientSession {
	t.Helper()
	f := newFixture(t, svc, logger)
	return f.connect(t, f.token(t, allScopes...))
}

// call runs the tool name with args and returns the result. A protocol error
// fails the test: bad input must come back as a tool error instead.
func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s %v: protocol error: %v", name, args, err)
	}
	return res
}

// textOf returns the text of the first content block of res.
func textOf(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("result has no content")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content[0] is %T, want *mcp.TextContent", res.Content[0])
	}
	return tc.Text
}

// decodeSearch reads the structured content of a search result.
func decodeSearch(t *testing.T, res *mcp.CallToolResult) (ids []string, next string) {
	t.Helper()
	if res.IsError {
		t.Fatalf("unexpected tool error: %s", textOf(t, res))
	}
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
		NextCursor string `json:"next_cursor"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	for _, it := range out.Items {
		ids = append(ids, it.ID)
	}
	return ids, out.NextCursor
}

// writeTools are the tools allowed to change data. Every other tool must say
// ReadOnlyHint. Adding a writing tool must be a conscious change of this test.
var writeTools = map[string]bool{"set_cart_quantity": true, "remove_from_cart": true}

// TestListToolsPinsTheSurface pins the whole tool surface: exactly six tools,
// two of which write, and every annotation. Adding a tool must be a
// conscious change of this test.
func TestListToolsPinsTheSurface(t *testing.T) {
	cs := connect(t, seededService(), discardLogger())
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range res.Tools {
		names = append(names, tool.Name)
		checkAnnotations(t, tool)
	}
	slices.Sort(names) // the order of tools is not part of the contract
	want := "get_product,list_in_stock_products,remove_from_cart,search_products,set_cart_quantity,view_cart"
	if got := strings.Join(names, ","); got != want {
		t.Errorf("tools = %s, want %s", got, want)
	}
}

// checkAnnotations fails t when tool is a read tool without ReadOnlyHint, a
// writing tool with it, a tool that is not marked closed-world, or a writing
// tool that is not idempotent.
func checkAnnotations(t *testing.T, tool *mcp.Tool) {
	t.Helper()
	a := tool.Annotations
	if a == nil {
		t.Errorf("%s has no annotations", tool.Name)
		return
	}
	if a.ReadOnlyHint == writeTools[tool.Name] {
		t.Errorf("%s: ReadOnlyHint = %v, but writing = %v", tool.Name, a.ReadOnlyHint, writeTools[tool.Name])
	}
	if writeTools[tool.Name] && !a.IdempotentHint {
		t.Errorf("%s replaces a value, so it must say IdempotentHint", tool.Name)
	}
	if open := a.OpenWorldHint; open == nil || *open {
		t.Errorf("%s must say OpenWorldHint=false (the marketplace is a closed domain)", tool.Name)
	}
}

// TestListInStockProducts checks the wrapper tool: only products in stock,
// the same paging as search, and the same message for a bad limit.
func TestListInStockProducts(t *testing.T) {
	cs := connect(t, seededService(), discardLogger())
	ids, next := decodeSearch(t, call(t, cs, "list_in_stock_products", map[string]any{"limit": 1}))
	if strings.Join(ids, ",") != "p1" || next == "" {
		t.Fatalf("page 1 = %v next %q, want [p1] and a cursor", ids, next)
	}
	ids, next = decodeSearch(t, call(t, cs, "list_in_stock_products", map[string]any{"limit": 1, "cursor": next}))
	if strings.Join(ids, ",") != "p3" || next != "" {
		t.Errorf("page 2 = %v next %q, want [p3] and no cursor (p2 is out of stock)", ids, next)
	}
	if res := call(t, cs, "list_in_stock_products", map[string]any{"limit": 101}); !res.IsError || !strings.Contains(textOf(t, res), "limit") {
		t.Errorf("limit 101: isError=%v text=%s", res.IsError, textOf(t, res))
	}
}

// TestSearchPagesThroughCursor walks all products two at a time and checks the
// cursor is handed back opaque and the last page has none.
func TestSearchPagesThroughCursor(t *testing.T) {
	cs := connect(t, seededService(), discardLogger())
	var all []string
	cursor := ""
	for range 5 { // a loop bound, so a bug cannot hang the test
		args := map[string]any{"limit": 2}
		if cursor != "" {
			args["cursor"] = cursor
		}
		ids, next := decodeSearch(t, call(t, cs, "search_products", args))
		all = append(all, ids...)
		if cursor = next; cursor == "" {
			break
		}
	}
	if got := strings.Join(all, ","); got != "p1,p2,p3" {
		t.Errorf("ids = %s, want p1,p2,p3", got)
	}
}

// TestSearchFilters checks that the filters reach the Service: the same
// results the REST API would give.
func TestSearchFilters(t *testing.T) {
	cs := connect(t, seededService(), discardLogger())
	tests := []struct {
		name string
		args map[string]any
		want string
	}{
		{"query is case-insensitive", map[string]any{"query": "HEADPHONES"}, "p1"},
		{"in stock only", map[string]any{"in_stock_only": true}, "p1,p3"},
		{"price range is inclusive", map[string]any{"min_price_satang": 29000, "max_price_satang": 99000}, "p2,p3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ids, _ := decodeSearch(t, call(t, cs, "search_products", tc.args))
			if got := strings.Join(ids, ","); got != tc.want {
				t.Errorf("ids = %s, want %s", got, tc.want)
			}
		})
	}
}

// TestSearchResultHidesDescription checks that seller-written text is not
// sent to the model.
func TestSearchResultHidesDescription(t *testing.T) {
	cs := connect(t, seededService(), discardLogger())
	res := call(t, cs, "search_products", map[string]any{})
	if text := textOf(t, res); strings.Contains(text, "Bluetooth") || strings.Contains(text, "description") {
		t.Errorf("result leaks the description: %s", text)
	}
}

// countingRepo counts Search calls to prove that bad input never reaches it.
type countingRepo struct {
	catalog.Repository
	searches int
}

// Search counts the call and delegates to the real repository. ctx and p are passed through.
func (r *countingRepo) Search(ctx context.Context, p catalog.SearchParams) ([]catalog.Product, error) {
	r.searches++
	return r.Repository.Search(ctx, p)
}

// TestBadInputIsAToolErrorAndMakesNoQuery covers each rule: the caller gets
// isError (so the model can fix its call) and storage is never touched.
func TestBadInputIsAToolErrorAndMakesNoQuery(t *testing.T) {
	tests := []struct {
		name     string
		args     map[string]any
		wantText string
	}{
		{"query over 100 characters", map[string]any{"query": strings.Repeat("ก", 101)}, "query"},
		{"limit above 100", map[string]any{"limit": 101}, "limit"},
		{"negative limit", map[string]any{"limit": -1}, "limit"},
		{"min above max", map[string]any{"min_price_satang": 500, "max_price_satang": 100}, "min_price"},
		{"cursor made up", map[string]any{"cursor": "***"}, "cursor"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &countingRepo{Repository: catalog.NewMemoryRepository()}
			cs := connect(t, catalog.NewService(repo), discardLogger())
			res := call(t, cs, "search_products", tc.args)
			if !res.IsError {
				t.Fatalf("IsError = false, want true; text: %s", textOf(t, res))
			}
			if text := textOf(t, res); !strings.Contains(text, tc.wantText) {
				t.Errorf("text = %q, want it to mention %q", text, tc.wantText)
			}
			if repo.searches != 0 {
				t.Errorf("repository searched %d times, want 0", repo.searches)
			}
		})
	}
}

// TestWrongTypeIsRejectedBySchema checks the SDK's own validation: a string
// where an integer belongs never reaches our handler, and the model gets a
// tool error it can read (not a protocol error it never sees).
func TestWrongTypeIsRejectedBySchema(t *testing.T) {
	repo := &countingRepo{Repository: catalog.NewMemoryRepository()}
	cs := connect(t, catalog.NewService(repo), discardLogger())
	res := call(t, cs, "search_products", map[string]any{"limit": "ten"}) // call fails on a protocol error
	if !res.IsError {
		t.Fatal("limit \"ten\" was accepted")
	}
	if text := textOf(t, res); !strings.Contains(text, "validating") {
		t.Errorf("text = %q, want the SDK's schema message", text)
	}
	if repo.searches != 0 {
		t.Errorf("repository searched %d times, want 0", repo.searches)
	}
}

// TestGetProduct covers the found and not-found paths.
func TestGetProduct(t *testing.T) {
	cs := connect(t, seededService(), discardLogger())

	res := call(t, cs, "get_product", map[string]any{"id": "p3"})
	if res.IsError || !strings.Contains(textOf(t, res), "USB-C Charger") {
		t.Errorf("get p3: isError=%v text=%s", res.IsError, textOf(t, res))
	}

	res = call(t, cs, "get_product", map[string]any{"id": "nope"})
	if !res.IsError || !strings.Contains(textOf(t, res), "not found") {
		t.Errorf("get nope: isError=%v text=%s", res.IsError, textOf(t, res))
	}

	res = call(t, cs, "get_product", map[string]any{"id": "  "})
	if !res.IsError {
		t.Error("blank id was accepted")
	}
}

// brokenRepo fails every call with an error that names internals.
type brokenRepo struct{ catalog.Repository }

// errLeak is the internal text that must never reach a client.
var errLeak = errors.New(`pq: relation "products" does not exist at /srv/db.go:42`)

// Search always fails with errLeak. The arguments are ignored.
func (brokenRepo) Search(context.Context, catalog.SearchParams) ([]catalog.Product, error) {
	return nil, errLeak
}

// Get always fails with errLeak. The arguments are ignored.
func (brokenRepo) Get(context.Context, string) (catalog.Product, error) {
	return catalog.Product{}, errLeak
}

// TestInternalErrorsAreFixedTextAndLogged checks that an unexpected failure
// shows the client a fixed sentence and puts the real error in the log.
func TestInternalErrorsAreFixedTextAndLogged(t *testing.T) {
	for name, args := range map[string]map[string]any{
		"search_products":        {},
		"list_in_stock_products": {},
		"get_product":            {"id": "p1"},
	} {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer // one buffer per tool, so a log line cannot come from another tool
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			cs := connect(t, catalog.NewService(brokenRepo{catalog.NewMemoryRepository()}), logger)

			res := call(t, cs, name, args)
			if !res.IsError {
				t.Fatal("IsError = false")
			}
			if text := textOf(t, res); text != "internal error: try again later" {
				t.Errorf("text = %q, want the fixed sentence", text)
			}
			if !strings.Contains(logs.String(), "relation") {
				t.Errorf("real error not logged: %s", logs.String())
			}
		})
	}
}

// panicRepo panics on every read, like a bug in storage code would.
type panicRepo struct{ catalog.Repository }

// Search panics with a message that names internals. The arguments are ignored.
func (panicRepo) Search(context.Context, catalog.SearchParams) ([]catalog.Product, error) {
	panic("secret internal state")
}

// Get panics with a message that names internals. The arguments are ignored.
func (panicRepo) Get(context.Context, string) (catalog.Product, error) {
	panic("secret internal state")
}

// TestPanicInAToolIsRecovered checks that a panic does not end the process
// (the SDK runs handlers outside net/http's recover), that the client sees the
// fixed sentence, and that the panic is logged. The same session keeps working.
func TestPanicInAToolIsRecovered(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	cs := connect(t, catalog.NewService(panicRepo{catalog.NewMemoryRepository()}), logger)

	for name, args := range map[string]map[string]any{
		"search_products": {},
		"get_product":     {"id": "p1"},
	} {
		res := call(t, cs, name, args)
		if !res.IsError {
			t.Fatalf("%s: IsError = false", name)
		}
		if text := textOf(t, res); text != "internal error: try again later" {
			t.Errorf("%s: text = %q, want the fixed sentence", name, text)
		}
	}
	if !strings.Contains(logs.String(), "secret internal state") {
		t.Errorf("panic not logged: %s", logs.String())
	}
}

// post sends body as an MCP POST to h at path /mcp with the given headers.
func post(t *testing.T, h http.Handler, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8081/mcp", strings.NewReader(body))
	req.RemoteAddr = "127.0.0.1:50000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// listToolsBody is a tools/list request. It has no initialize before it: in
// stateless mode every request stands alone.
const listToolsBody = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`

// TestHTTPStateless checks the transport rules: a POST works on its own, GET
// and DELETE are 405 (no session to resume or end), a foreign Host is refused
// (DNS rebinding) and so is a cross-site browser request.
func TestHTTPStateless(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	h := mcpapi.NewHandler(f.deps, f.logger)
	asAgent := map[string]string{"Authorization": "Bearer " + f.token(t, allScopes...)}

	if rec := post(t, h, listToolsBody, asAgent); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "search_products") {
		t.Errorf("POST tools/list = %d %s, want 200 with search_products", rec.Code, rec.Body.String())
	}
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		req := httptest.NewRequest(method, "http://127.0.0.1:8081/mcp", nil)
		req.RemoteAddr = "127.0.0.1:50000"
		req.Header.Set("Authorization", asAgent["Authorization"])
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s = %d, want 405", method, rec.Code)
		}
	}
	if code := postToRealServer(t, h, "evil.example", asAgent["Authorization"]); code != http.StatusForbidden {
		t.Errorf("foreign Host = %d, want 403", code)
	}
	crossSite := map[string]string{"Sec-Fetch-Site": "cross-site", "Authorization": asAgent["Authorization"]}
	if rec := post(t, h, listToolsBody, crossSite); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d, want 403", rec.Code)
	}
}

// TestHTTPBodyLimit checks that a body over the limit is refused with 413.
func TestHTTPBodyLimit(t *testing.T) {
	f := newFixture(t, seededService(), discardLogger())
	h := mcpapi.NewHandler(f.deps, f.logger)
	big := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"pad":"` + strings.Repeat("a", 70<<10) + `"}}`
	asAgent := map[string]string{"Authorization": "Bearer " + f.token(t, allScopes...)}
	if rec := post(t, h, big, asAgent); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("70 KiB body = %d, want 413", rec.Code)
	}
}

// postToRealServer sends a tools/list POST to h through a real loopback
// listener, with the Host header set to host and the Authorization header set
// to authorization, and returns the status code. A
// real listener is needed because the SDK finds out "this arrived on a
// loopback address" from the connection, which httptest.NewRecorder does not
// have.
func postToRealServer(t *testing.T, h http.Handler, host, authorization string) int {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(listToolsBody))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = host
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close() // the body is not needed, only the status
	return resp.StatusCode
}
