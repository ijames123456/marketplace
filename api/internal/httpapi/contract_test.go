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

// contractCase is one request of TestResponsesMatchOpenAPI.
type contractCase struct {
	name        string
	handler     http.Handler
	method      string
	target      string
	contentType string
	body        string
	want        int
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

	down, _ := newHandler(stubRepo{fail: func(context.Context) error {
		return errors.New("down")
	}}, time.Second)
	// hang waits for the request deadline, so 503 is guaranteed. A tiny timeout
	// on a fast repository is not: the work can finish before the timer fires.
	hang, _ := newHandler(stubRepo{fail: func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}}, 10*time.Millisecond)

	// covered records every "METHOD /path status" that a case really produced.
	covered := map[string]bool{}
	// The spec speaks in templates (/products/{id}), requests carry real URLs
	// (/products/p1). A ServeMux with the same patterns translates between them.
	// Its handlers are never called.
	routes := http.NewServeMux()
	for _, p := range []string{"GET /healthz", "GET /products", "POST /products", "GET /products/{id}"} {
		routes.Handle(p, http.NotFoundHandler())
	}
	tests := []contractCase{
		{"health", ok, "GET", "/healthz", "", "", 200},
		{"list", ok, "GET", "/products", "", "", 200},
		{"list with a next page", ok, "GET", "/products?limit=1", "", "", 200},
		{"list with no match", ok, "GET", "/products?q=laptop", "", "", 200},
		{"list bad in_stock", ok, "GET", "/products?in_stock=maybe", "", "", 400},
		{"list bad limit", ok, "GET", "/products?limit=0", "", "", 422},
		{"list too slow", slow, "GET", "/products", "", "", 503},
		{"get", ok, "GET", "/products/p1", "", "", 200},
		{"get unknown", ok, "GET", "/products/nope", "", "", 404},
		{"get with broken storage", broken, "GET", "/products/p1", "", "", 500},
		{"list with broken storage", down, "GET", "/products", "", "", 500},
		{"create with broken storage", down, "POST", "/products", jsonType, valid, 500},
		{"create too slow", hang, "POST", "/products", jsonType, valid, 503},
		{"get too slow", hang, "GET", "/products/p1", "", "", 503},
		{"create", ok, "POST", "/products", jsonType, `{"name":"x","price_satang":1}`, 201},
		{"create malformed", ok, "POST", "/products", jsonType, `{`, 400},
		{"create too large", ok, "POST", "/products", jsonType, `{"name":"` + strings.Repeat("a", 70_000) + `"}`, 413},
		{"create wrong type", ok, "POST", "/products", "text/plain", `x`, 415},
		{"create invalid", ok, "POST", "/products", jsonType, `{"name":"","price_satang":0}`, 422},
	}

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
