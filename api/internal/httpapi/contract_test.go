package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"
	verrors "github.com/pb33f/libopenapi-validator/errors"
	v3 "github.com/pb33f/libopenapi/datamodel/high/v3"
)

// newContractValidator loads the same openapi.yaml that clients read. The test
// keeps no copy of the schemas: a second copy could drift from the first.
// It stops t with Fatal if the file cannot be read or parsed, and returns the
// validator.
func newContractValidator(t *testing.T) validator.Validator {
	t.Helper()
	spec, err := os.ReadFile("../../openapi.yaml") // go test runs in the package directory
	if err != nil {
		t.Fatal(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatalf("parse openapi.yaml: %v", err)
	}
	v, errs := validator.NewValidator(doc)
	if len(errs) > 0 {
		t.Fatalf("build validator: %v", errors.Join(errs...))
	}
	return v
}

// TestOpenAPIDocumentIsValid validates openapi.yaml against the OpenAPI
// specification. t is the test; it returns nothing.
//
// The document itself must be legal OpenAPI before it can judge anything else.
func TestOpenAPIDocumentIsValid(t *testing.T) {
	ok, errs := newContractValidator(t).ValidateDocument()
	if !ok {
		reportValidationErrors(t, errs)
	}
}

// reportValidationErrors reports every entry of errs through t.Errorf.
func reportValidationErrors(t *testing.T, errs []*verrors.ValidationError) {
	t.Helper()
	for _, e := range errs {
		t.Errorf("%s: %s %v", e.Message, e.Reason, e.SchemaValidationErrors)
	}
}

// stubRepo fails every storage call with whatever fail returns. failingRepo
// only overrides Get: calling Search on it panics, and recoverer turns that
// into a 500, so a test would pass for the wrong reason.
type stubRepo struct {
	catalog.Repository
	fail func(context.Context) error
}

// Get ignores the id and returns the error from s.fail(ctx).
func (s stubRepo) Get(ctx context.Context, _ string) (catalog.Product, error) {
	return catalog.Product{}, s.fail(ctx)
}

// Search ignores the params and returns the error from s.fail(ctx).
func (s stubRepo) Search(ctx context.Context, _ catalog.SearchParams) ([]catalog.Product, error) {
	return nil, s.fail(ctx)
}

// Save ignores the product and returns the error from s.fail(ctx).
func (s stubRepo) Save(ctx context.Context, _ catalog.Product) error { return s.fail(ctx) }

// CreateOnce ignores its arguments and returns the error from s.fail(ctx).
func (s stubRepo) CreateOnce(ctx context.Context, _ catalog.Product, _ catalog.IdempotencyKey) (catalog.Product, error) {
	return catalog.Product{}, s.fail(ctx)
}

// stubAuthRepo is stubRepo for users and sessions.
type stubAuthRepo struct {
	auth.Repository
	fail func(context.Context) error
}

// CreateUser returns the error from s.fail(ctx).
func (s stubAuthRepo) CreateUser(ctx context.Context, _ auth.User) error { return s.fail(ctx) }

// UserByEmail returns the error from s.fail(ctx).
func (s stubAuthRepo) UserByEmail(ctx context.Context, _ string) (auth.User, error) {
	return auth.User{}, s.fail(ctx)
}

// UserBySession returns the error from s.fail(ctx).
func (s stubAuthRepo) UserBySession(ctx context.Context, _ []byte, _ time.Time) (auth.User, error) {
	return auth.User{}, s.fail(ctx)
}

// DeleteSession returns the error from s.fail(ctx).
func (s stubAuthRepo) DeleteSession(ctx context.Context, _ []byte) error { return s.fail(ctx) }

// stubCartRepo is stubRepo for carts.
type stubCartRepo struct {
	cart.Repository
	fail func(context.Context) error
}

// Items returns the error from s.fail(ctx).
func (s stubCartRepo) Items(ctx context.Context, _ string) ([]cart.Item, error) {
	return nil, s.fail(ctx)
}

// SetItem returns the error from s.fail(ctx).
func (s stubCartRepo) SetItem(ctx context.Context, _ string, _ cart.Item) error { return s.fail(ctx) }

// RemoveItem returns the error from s.fail(ctx).
func (s stubCartRepo) RemoveItem(ctx context.Context, _, _ string) error { return s.fail(ctx) }

// failDown returns the error of storage that is down.
func failDown(context.Context) error { return errors.New("down") }

// failHang waits for the request deadline and returns its error.
func failHang(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

// contractCase is one request of TestResponsesMatchOpenAPI.
type contractCase struct {
	name        string
	handler     http.Handler
	method      string
	target      string
	contentType string
	body        string
	want        int
	cookie      *http.Cookie // nil: not logged in
	fetchSite   string       // Sec-Fetch-Site, as a browser would send it
	idemKey     string       // Idempotency-Key; "": not sent
}

// TestResponsesMatchOpenAPI sends one request per documented status, checks
// every response against openapi.yaml, then checks that every status the
// spec promises was produced. t is the test; it returns nothing.
func TestResponsesMatchOpenAPI(t *testing.T) {
	v := newContractValidator(t)

	ok, _ := newHandler(seededRepo(), time.Second)
	broken, _ := newHandler(failingRepo{err: errors.New("boom")}, time.Second)
	slow, _ := newHandler(blockingRepo{observed: make(chan error, 1)}, 10*time.Millisecond)

	const jsonType = "application/json"
	const valid = `{"name":"x","price_satang":1}`

	down, _ := newHandler(stubRepo{fail: failDown}, time.Second)
	// hang waits for the request deadline, so 503 is guaranteed. A tiny timeout
	// on a fast repository is not: the work can finish before the timer fires.
	hang, _ := newHandler(stubRepo{fail: failHang}, 10*time.Millisecond)
	authDown, _ := newHandlerWith(seededRepo(), stubAuthRepo{fail: failDown}, time.Second)
	authHang, _ := newHandlerWith(seededRepo(), stubAuthRepo{fail: failHang}, 10*time.Millisecond)

	// A broken or slow cart store behind working users and products.
	cartDownBase, _ := newHandlerWithCarts(seededRepo(), auth.NewMemoryRepository(), stubCartRepo{fail: failDown}, time.Second)
	cartHangBase, _ := newHandlerWithCarts(seededRepo(), auth.NewMemoryRepository(), stubCartRepo{fail: failHang}, 100*time.Millisecond)
	const one = `{"quantity":1}`

	// Made before the table: the rows below need a user that already exists.
	cookie := loginCookie(t, ok)
	creator := withCookie(ok, cookie)
	downCreator, hangCreator := loggedIn(t, down), loggedIn(t, hang)
	cartDown, cartHang := loggedIn(t, cartDownBase), loggedIn(t, cartHangBase)
	capBase, _ := newHandlerWith(seededRepo(), cappedTokens{auth.NewMemoryRepository()}, time.Second)
	capped := loggedIn(t, capBase)
	anyCookie := &http.Cookie{Name: sessionCookie, Value: "x"}
	const newUser = `{"email":"new@example.com","password":"correct horse battery staple"}`
	const wrong = `{"email":"somchai@example.com","password":"wrong password entirely"}`
	huge := `{"email":"` + strings.Repeat("a", 70_000) + `"}`
	const grant = `{"name":"shopping helper","scopes":["products:read","cart:read"]}`

	// covered records every "METHOD /path status" that a case really produced.
	covered := map[string]bool{}
	// The spec speaks in templates (/products/{id}), requests carry real URLs
	// (/products/p1). A ServeMux with the same patterns translates between them.
	// Its handlers are never called.
	routes := http.NewServeMux()
	for _, p := range []string{
		"GET /healthz", "GET /products", "POST /products", "GET /products/{id}",
		"POST /users", "POST /sessions", "DELETE /sessions/current", "GET /me",
		"GET /cart", "PUT /cart/items/{product_id}", "DELETE /cart/items/{product_id}",
		"POST /agent-tokens", "DELETE /agent-tokens/{id}",
	} {
		routes.Handle(p, http.NotFoundHandler())
	}
	tests := []contractCase{
		{name: "health", handler: ok, method: "GET", target: "/healthz", want: 200},
		{name: "list", handler: ok, method: "GET", target: "/products", want: 200},
		{name: "list with a next page", handler: ok, method: "GET", target: "/products?limit=1", want: 200},
		{name: "list with no match", handler: ok, method: "GET", target: "/products?q=laptop", want: 200},
		{name: "list bad in_stock", handler: ok, method: "GET", target: "/products?in_stock=maybe", want: 400},
		{name: "list bad limit", handler: ok, method: "GET", target: "/products?limit=0", want: 422},
		{name: "list too slow", handler: slow, method: "GET", target: "/products", want: 503},
		{name: "get", handler: ok, method: "GET", target: "/products/p1", want: 200},
		{name: "get unknown", handler: ok, method: "GET", target: "/products/nope", want: 404},
		{name: "get with broken storage", handler: broken, method: "GET", target: "/products/p1", want: 500},
		{name: "list with broken storage", handler: down, method: "GET", target: "/products", want: 500},
		{name: "create with broken storage", handler: downCreator, method: "POST", target: "/products", contentType: jsonType, body: valid, want: 500},
		{name: "create too slow", handler: hangCreator, method: "POST", target: "/products", contentType: jsonType, body: valid, want: 503},
		{name: "get too slow", handler: hang, method: "GET", target: "/products/p1", want: 503},
		{name: "create", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: `{"name":"x","price_satang":1}`, want: 201},
		{name: "create malformed", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: `{`, want: 400},
		{name: "create too large", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: `{"name":"` + strings.Repeat("a", 70_000) + `"}`, want: 413},
		{name: "create wrong type", handler: creator, method: "POST", target: "/products", contentType: "text/plain", body: `x`, want: 415},
		{name: "create invalid", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: `{"name":"","price_satang":0}`, want: 422},
	}
	tests = append(tests,
		contractCase{name: "create without login", handler: ok, method: "POST", target: "/products", contentType: jsonType, body: valid, want: 401},
		// The first three share one key and run in this order. They check response
		// shapes only; idempotency_test.go checks that the replay creates nothing.
		contractCase{name: "create with a key", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: valid, idemKey: "k1", want: 201},
		contractCase{name: "create replayed", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: valid, idemKey: "k1", want: 201},
		contractCase{name: "create key reused", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: `{"name":"y","price_satang":1}`, idemKey: "k1", want: 422},
		contractCase{name: "create bad key", handler: creator, method: "POST", target: "/products", contentType: jsonType, body: valid, idemKey: "two words", want: 400},
		contractCase{name: "create with key, broken storage", handler: downCreator, method: "POST", target: "/products", contentType: jsonType, body: valid, idemKey: "k1", want: 500},
		contractCase{name: "create with key, too slow", handler: hangCreator, method: "POST", target: "/products", contentType: jsonType, body: valid, idemKey: "k1", want: 503},
		contractCase{name: "create cross-site", handler: ok, method: "POST", target: "/products", contentType: jsonType, body: valid, fetchSite: "cross-site", want: 403},

		contractCase{name: "register", handler: ok, method: "POST", target: "/users", contentType: jsonType, body: newUser, want: 201},
		contractCase{name: "register malformed", handler: ok, method: "POST", target: "/users", contentType: jsonType, body: `{`, want: 400},
		contractCase{name: "register cross-site", handler: ok, method: "POST", target: "/users", contentType: jsonType, body: newUser, fetchSite: "cross-site", want: 403},
		contractCase{name: "register taken email", handler: ok, method: "POST", target: "/users", contentType: jsonType, body: credentials, want: 409},
		contractCase{name: "register too large", handler: ok, method: "POST", target: "/users", contentType: jsonType, body: huge, want: 413},
		contractCase{name: "register wrong type", handler: ok, method: "POST", target: "/users", contentType: "text/plain", body: `x`, want: 415},
		contractCase{name: "register invalid", handler: ok, method: "POST", target: "/users", contentType: jsonType, body: `{"email":"x","password":"y"}`, want: 422},
		contractCase{name: "register broken storage", handler: authDown, method: "POST", target: "/users", contentType: jsonType, body: newUser, want: 500},
		contractCase{name: "register too slow", handler: authHang, method: "POST", target: "/users", contentType: jsonType, body: newUser, want: 503},

		contractCase{name: "login", handler: ok, method: "POST", target: "/sessions", contentType: jsonType, body: credentials, want: 201},
		contractCase{name: "login malformed", handler: ok, method: "POST", target: "/sessions", contentType: jsonType, body: `{`, want: 400},
		contractCase{name: "login wrong password", handler: ok, method: "POST", target: "/sessions", contentType: jsonType, body: wrong, want: 401},
		contractCase{name: "login cross-site", handler: ok, method: "POST", target: "/sessions", contentType: jsonType, body: credentials, fetchSite: "cross-site", want: 403},
		contractCase{name: "login too large", handler: ok, method: "POST", target: "/sessions", contentType: jsonType, body: huge, want: 413},
		contractCase{name: "login wrong type", handler: ok, method: "POST", target: "/sessions", contentType: "text/plain", body: `x`, want: 415},
		contractCase{name: "login broken storage", handler: authDown, method: "POST", target: "/sessions", contentType: jsonType, body: credentials, want: 500},
		contractCase{name: "login too slow", handler: authHang, method: "POST", target: "/sessions", contentType: jsonType, body: credentials, want: 503},

		contractCase{name: "me", handler: ok, method: "GET", target: "/me", cookie: cookie, want: 200},
		contractCase{name: "me without cookie", handler: ok, method: "GET", target: "/me", want: 401},
		contractCase{name: "me broken storage", handler: authDown, method: "GET", target: "/me", cookie: anyCookie, want: 500},
		contractCase{name: "me too slow", handler: authHang, method: "GET", target: "/me", cookie: anyCookie, want: 503},

		contractCase{name: "cart set", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: one, cookie: cookie, want: 200},
		contractCase{name: "cart view", handler: ok, method: "GET", target: "/cart", cookie: cookie, want: 200},
		contractCase{name: "cart without cookie", handler: ok, method: "GET", target: "/cart", want: 401},
		contractCase{name: "cart broken storage", handler: cartDown, method: "GET", target: "/cart", want: 500},
		contractCase{name: "cart too slow", handler: cartHang, method: "GET", target: "/cart", want: 503},
		contractCase{name: "cart set malformed", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: `{`, cookie: cookie, want: 400},
		contractCase{name: "cart set without cookie", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: one, want: 401},
		contractCase{name: "cart set cross-site", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: one, cookie: cookie, fetchSite: "cross-site", want: 403},
		contractCase{name: "cart set unknown product", handler: ok, method: "PUT", target: "/cart/items/nope", contentType: jsonType, body: one, cookie: cookie, want: 404},
		contractCase{name: "cart set over stock", handler: ok, method: "PUT", target: "/cart/items/p2", contentType: jsonType, body: one, cookie: cookie, want: 409},
		contractCase{name: "cart set too large", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: huge, cookie: cookie, want: 413},
		contractCase{name: "cart set wrong type", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: "text/plain", body: `x`, cookie: cookie, want: 415},
		contractCase{name: "cart set invalid", handler: ok, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: `{"quantity":0}`, cookie: cookie, want: 422},
		contractCase{name: "cart set broken storage", handler: cartDown, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: one, want: 500},
		contractCase{name: "cart set too slow", handler: cartHang, method: "PUT", target: "/cart/items/p1", contentType: jsonType, body: one, want: 503},
		contractCase{name: "cart remove", handler: ok, method: "DELETE", target: "/cart/items/p1", cookie: cookie, want: 200},
		contractCase{name: "cart remove without cookie", handler: ok, method: "DELETE", target: "/cart/items/p1", want: 401},
		contractCase{name: "cart remove cross-site", handler: ok, method: "DELETE", target: "/cart/items/p1", cookie: cookie, fetchSite: "cross-site", want: 403},
		contractCase{name: "cart remove broken storage", handler: cartDown, method: "DELETE", target: "/cart/items/p1", want: 500},
		contractCase{name: "cart remove too slow", handler: cartHang, method: "DELETE", target: "/cart/items/p1", want: 503},

		contractCase{name: "agent token create", handler: ok, method: "POST", target: "/agent-tokens", contentType: jsonType, body: grant, cookie: cookie, want: 201},
		contractCase{name: "agent token create at the cap", handler: capped, method: "POST", target: "/agent-tokens", contentType: jsonType, body: grant, want: 409},
		contractCase{name: "agent token create malformed", handler: ok, method: "POST", target: "/agent-tokens", contentType: jsonType, body: `{`, cookie: cookie, want: 400},
		contractCase{name: "agent token create without cookie", handler: ok, method: "POST", target: "/agent-tokens", contentType: jsonType, body: grant, want: 401},
		contractCase{name: "agent token create cross-site", handler: ok, method: "POST", target: "/agent-tokens", contentType: jsonType, body: grant, cookie: cookie, fetchSite: "cross-site", want: 403},
		contractCase{name: "agent token create too large", handler: ok, method: "POST", target: "/agent-tokens", contentType: jsonType, body: huge, cookie: cookie, want: 413},
		contractCase{name: "agent token create wrong type", handler: ok, method: "POST", target: "/agent-tokens", contentType: "text/plain", body: `x`, cookie: cookie, want: 415},
		contractCase{name: "agent token create invalid", handler: ok, method: "POST", target: "/agent-tokens", contentType: jsonType, body: `{"name":"","scopes":["root"]}`, cookie: cookie, want: 422},
		contractCase{name: "agent token create broken storage", handler: authDown, method: "POST", target: "/agent-tokens", contentType: jsonType, body: grant, cookie: anyCookie, want: 500},
		contractCase{name: "agent token create too slow", handler: authHang, method: "POST", target: "/agent-tokens", contentType: jsonType, body: grant, cookie: anyCookie, want: 503},
		contractCase{name: "agent token delete", handler: ok, method: "DELETE", target: "/agent-tokens/at_1", cookie: cookie, want: 204},
		contractCase{name: "agent token delete without cookie", handler: ok, method: "DELETE", target: "/agent-tokens/at_1", want: 401},
		contractCase{name: "agent token delete cross-site", handler: ok, method: "DELETE", target: "/agent-tokens/at_1", cookie: cookie, fetchSite: "cross-site", want: 403},
		contractCase{name: "agent token delete broken storage", handler: authDown, method: "DELETE", target: "/agent-tokens/at_1", cookie: anyCookie, want: 500},
		contractCase{name: "agent token delete too slow", handler: authHang, method: "DELETE", target: "/agent-tokens/at_1", cookie: anyCookie, want: 503},

		// Last: it ends the session that "me" uses.
		contractCase{name: "logout cross-site", handler: ok, method: "DELETE", target: "/sessions/current", cookie: cookie, fetchSite: "cross-site", want: 403},
		contractCase{name: "logout broken storage", handler: authDown, method: "DELETE", target: "/sessions/current", cookie: anyCookie, want: 500},
		contractCase{name: "logout too slow", handler: authHang, method: "DELETE", target: "/sessions/current", cookie: anyCookie, want: 503},
		contractCase{name: "logout", handler: ok, method: "DELETE", target: "/sessions/current", cookie: cookie, want: 204},
	)

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runContractCase(t, v, routes, covered, tc) })
	}

	// The loop above checks "what we send matches the spec". This checks the
	// other direction: "everything the spec promises was sent at least once".
	// Running a single subtest with -run will therefore report false gaps.
	assertSpecCovered(t, covered)
}

// runContractCase sends tc's request, records "METHOD /template status" in
// covered (routes maps the URL to its template), checks the status and
// validates the response with v. It reports failures through t.
func runContractCase(t *testing.T, v validator.Validator, routes *http.ServeMux, covered map[string]bool, tc contractCase) {
	req := httptest.NewRequest(tc.method, tc.target, strings.NewReader(tc.body))
	if tc.contentType != "" {
		req.Header.Set("Content-Type", tc.contentType)
	}
	if tc.cookie != nil {
		req.AddCookie(tc.cookie)
	}
	if tc.fetchSite != "" {
		req.Header.Set("Sec-Fetch-Site", tc.fetchSite)
	}
	if tc.idemKey != "" {
		req.Header.Set("Idempotency-Key", tc.idemKey)
	}
	rec := httptest.NewRecorder()
	tc.handler.ServeHTTP(rec, req)
	// Record what actually happened (rec.Code), not what we hoped (tc.want).
	_, pattern := routes.Handler(req)
	covered[pattern+" "+strconv.Itoa(rec.Code)] = true

	if rec.Code != tc.want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.want, rec.Body)
	}
	// Only the RESPONSE is checked: many cases send invalid requests on purpose.
	valid, errs := v.ValidateHttpResponse(req, rec.Result())
	if !valid {
		reportValidationErrors(t, errs)
	}
}

// assertSpecCovered reports, through t, every "METHOD /path status" in
// openapi.yaml that is missing from covered. It returns nothing.
func assertSpecCovered(t *testing.T, covered map[string]bool) {
	t.Helper() // report failures at the caller's line
	spec, err := os.ReadFile("../../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatal(err)
	}
	model, err := doc.BuildV3Model()
	if err != nil {
		t.Fatal(err)
	}
	// path -> operation (method) -> status code, one function per level.
	for path, item := range model.Model.Paths.PathItems.FromOldest() {
		assertPathCovered(t, path, item, covered)
	}
}

// assertPathCovered checks every operation (method) of one spec path.
func assertPathCovered(t *testing.T, path string, item *v3.PathItem, covered map[string]bool) {
	t.Helper()
	for method, op := range item.GetOperations().FromOldest() {
		assertOperationCovered(t, strings.ToUpper(method)+" "+path, op, covered)
	}
}

// assertOperationCovered checks every response code of one operation;
// prefix is "METHOD /path".
func assertOperationCovered(t *testing.T, prefix string, op *v3.Operation, covered map[string]bool) {
	t.Helper()
	for code := range op.Responses.Codes.KeysFromOldest() {
		assertCovered(t, prefix+" "+code, covered)
	}
}

// assertCovered reports key through t unless covered contains it.
func assertCovered(t *testing.T, key string, covered map[string]bool) {
	t.Helper()
	if !covered[key] {
		t.Errorf("no test case for %s", key)
	}
}
