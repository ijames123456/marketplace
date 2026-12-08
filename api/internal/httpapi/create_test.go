package httpapi

import (
	"context"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

// post sends POST target with body to h, with Content-Type contentType (none
// when it is ""), and returns the recorded response.
func post(h http.Handler, target, contentType, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// idPattern matches a server-assigned product ID.
var idPattern = regexp.MustCompile(`^p_[0-9a-f]{32}$`)

// TestCreateProduct checks a successful POST: 201, trimmed fields, a fresh
// ID and a Location that really works. t is the test; it returns nothing.
func TestCreateProduct(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)

	// Charset parameter and surrounding spaces in strings must be accepted/trimmed.
	rec := post(h, "/products", "application/json; charset=utf-8",
		`{"name":"  Mechanical Keyboard ","description":"Brown switches","price_satang":249000,"stock":3}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body: %s", rec.Code, rec.Body)
	}
	got := decode[productDTO](t, rec)
	if !idPattern.MatchString(got.ID) {
		t.Errorf("id = %q, want p_ + 32 hex characters", got.ID)
	}
	if got.Name != "Mechanical Keyboard" || got.PriceSatang != 249000 || got.Stock != 3 || !got.InStock {
		t.Errorf("unexpected body: %+v", got)
	}
	if loc := rec.Header().Get("Location"); loc != "/products/"+got.ID {
		t.Errorf("Location = %q, want /products/%s", loc, got.ID)
	}

	// The Location really works.
	again := get(h, rec.Header().Get("Location"))
	if again.Code != http.StatusOK || decode[productDTO](t, again) != got {
		t.Errorf("GET %s = %d %s", rec.Header().Get("Location"), again.Code, again.Body)
	}
}

// TestCreateProductIDsAreUnique creates 50 products and checks that no ID
// repeats. t is the test; it returns nothing.
func TestCreateProductIDsAreUnique(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		rec := post(h, "/products", "application/json", `{"name":"x","price_satang":1}`)
		markUnique(t, seen, decode[productDTO](t, rec).ID)
	}
}

// markUnique adds id to seen. It stops t with Fatal if id was already there.
func markUnique(t *testing.T, seen map[string]bool, id string) {
	t.Helper()
	if seen[id] {
		t.Fatalf("duplicate id %q", id)
	}
	seen[id] = true
}

// TestCreateProductStockDefaultsToZero checks that an omitted stock means 0.
// t is the test; it returns nothing.
func TestCreateProductStockDefaultsToZero(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	rec := post(h, "/products", "application/json", `{"name":"x","price_satang":1}`)
	got := decode[productDTO](t, rec)
	if rec.Code != http.StatusCreated || got.Stock != 0 || got.InStock {
		t.Errorf("status %d, body %+v", rec.Code, got)
	}
}

// TestCreateProductValidation checks that invalid fields give 422 with the
// public field names. t is the test; it returns nothing.
func TestCreateProductValidation(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	rec := post(h, "/products", "application/json", `{"name":"   ","price_satang":0,"stock":-1}`)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422; body: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q", ct)
	}
	p := decode[problem](t, rec)
	var fields []string
	for _, e := range p.Errors {
		fields = append(fields, e.Field)
	}
	// The domain calls it "price"; clients send and read "price_satang".
	if strings.Join(fields, ",") != "name,price_satang,stock" {
		t.Errorf("error fields = %v, want [name price_satang stock]", fields)
	}
}

// TestCreateProductLengthLimitsCountCharactersNotBytes checks the 200-character
// name limit with Thai text. t is the test; it returns nothing.
func TestCreateProductLengthLimitsCountCharactersNotBytes(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	// body returns a valid create request whose name is n Thai characters.
	body := func(n int) string {
		return `{"name":"` + strings.Repeat("ก", n) + `","price_satang":1}` // Thai: 3 bytes per character
	}
	if rec := post(h, "/products", "application/json", body(200)); rec.Code != http.StatusCreated {
		t.Errorf("200 characters: status %d, want 201", rec.Code)
	}
	if rec := post(h, "/products", "application/json", body(201)); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("201 characters: status %d, want 422", rec.Code)
	}
}

// badRequestCase is one row of TestCreateProductRejectsBadRequests.
type badRequestCase struct {
	name        string
	contentType string
	body        string
	wantStatus  int
}

// TestCreateProductRejectsBadRequests checks that malformed requests get the
// right 4xx, a problem body, no Location and store nothing. t is the test.
func TestCreateProductRejectsBadRequests(t *testing.T) {
	tests := []badRequestCase{
		{"no content type", "", `{"name":"x","price_satang":1}`, 415},
		{"wrong content type", "text/plain", `{"name":"x","price_satang":1}`, 415},
		{"form content type", "application/x-www-form-urlencoded", `name=x`, 415},
		{"empty body", "application/json", ``, 400},
		{"not json", "application/json", `hello`, 400},
		{"truncated json", "application/json", `{"name":"x"`, 400},
		{"array instead of object", "application/json", `[1,2]`, 400},
		{"unknown field (typo)", "application/json", `{"name":"x","pirce":5}`, 400},
		{"client-chosen id", "application/json", `{"id":"p1","name":"x","price_satang":1}`, 400},
		{"client-chosen in_stock", "application/json", `{"name":"x","price_satang":1,"in_stock":true}`, 400},
		{"price as string", "application/json", `{"name":"x","price_satang":"100"}`, 400},
		{"price with fraction", "application/json", `{"name":"x","price_satang":1.5}`, 400},
		{"stock too large for int", "application/json", `{"name":"x","price_satang":1,"stock":1e30}`, 400},
		{"name as number", "application/json", `{"name":5,"price_satang":1}`, 400},
		{"two objects", "application/json", `{"name":"x","price_satang":1}{"name":"y"}`, 400},
		{"trailing garbage", "application/json", `{"name":"x","price_satang":1} xyz`, 400},
		{"body over the limit", "application/json",
			`{"name":"x","price_satang":1,"description":"` + strings.Repeat("a", maxBodyBytes) + `"}`, 413},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runBadRequestCase(t, tc) })
	}
}

// runBadRequestCase posts tc's request to a fresh handler and checks the
// rejection. It reports failures through t and returns nothing.
func runBadRequestCase(t *testing.T, tc badRequestCase) {
	repo := seededRepo()
	h, _ := newHandler(repo, time.Second)
	h = loggedIn(t, h)

	rec := post(h, "/products", tc.contentType, tc.body)

	if rec.Code != tc.wantStatus {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.wantStatus, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	if rec.Header().Get("Location") != "" {
		t.Error("an error response must not carry a Location header")
	}
	// Nothing was stored: still exactly the 3 seeded products.
	all, err := repo.Search(context.Background(), catalog.SearchParams{Limit: 100})
	if err != nil || len(all) != 3 {
		t.Errorf("store changed: %d products, err %v", len(all), err)
	}
}

// TestCreateProductCannotOverwriteExisting posts a body that names p1's ID and
// checks that p1 is unchanged. t is the test; it returns nothing.
//
// A client must not be able to overwrite an existing product by naming its ID.
func TestCreateProductCannotOverwriteExisting(t *testing.T) {
	repo := seededRepo()
	h, _ := newHandler(repo, time.Second)
	h = loggedIn(t, h)
	post(h, "/products", "application/json", `{"id":"p1","name":"HACKED","price_satang":1}`)

	p, err := repo.Get(context.Background(), "p1")
	if err != nil || p.Name != "Wireless Headphones" {
		t.Errorf("p1 = %+v, err %v", p, err)
	}
}
