package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// seededRepo returns a fresh MemoryRepository holding p1 (stock 5),
// p2 (stock 0) and p3 (stock 12).
func seededRepo() *catalog.MemoryRepository {
	return catalog.NewMemoryRepository(
		catalog.Product{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth", Price: 189000, Stock: 5},
		catalog.Product{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
		catalog.Product{ID: "p3", Name: "USB-C Charger", Description: "65W", Price: 99000, Stock: 12},
	)
}

// newHandler returns the full handler (middleware included) and a buffer
// holding everything that was logged.
// repo backs the catalog; timeout is the per-request deadline. Users live in
// a new memory repository.
func newHandler(repo catalog.Repository, timeout time.Duration) (http.Handler, *bytes.Buffer) {
	return newHandlerWith(repo, auth.NewMemoryRepository(), timeout)
}

// newHandlerWith is newHandler with the user storage chosen by the caller.
func newHandlerWith(repo catalog.Repository, users auth.Repository, timeout time.Duration) (http.Handler, *bytes.Buffer) {
	return newHandlerWithCarts(repo, users, cart.NewMemoryRepository(), timeout)
}

// newHandlerWithCarts is newHandlerWith with the cart storage chosen too.
func newHandlerWithCarts(repo catalog.Repository, users auth.Repository, carts cart.Repository, timeout time.Duration) (http.Handler, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	// The cheapest cost argon2 allows here: the real one is slow under -race.
	authSvc, err := auth.NewService(users, auth.HashParams{Memory: 64, Time: 1, Threads: 1})
	if err != nil {
		panic(err) // only when the system has no randomness
	}
	svc := catalog.NewService(repo)
	return NewHandler(svc, authSvc, cart.NewService(carts, svc), logger, timeout), logs
}

// get sends GET target to h and returns the recorded response.
func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

// decode unmarshals rec's body into a T and returns it. It stops t with Fatal
// when the body is not valid JSON for T.
func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body is not valid JSON: %v\nbody: %s", err, rec.Body.String())
	}
	return v
}

// listCase is one row of TestListProducts.
type listCase struct {
	name    string
	target  string
	wantIDs []string
}

// TestListProducts checks GET /products with search and filter, including
// an empty result encoded as []. t is the test; it returns nothing.
func TestListProducts(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)

	tests := []listCase{
		{"all", "/products", []string{"p1", "p2", "p3"}},
		{"search", "/products?q=charger", []string{"p3"}},
		{"in stock only", "/products?in_stock=true", []string{"p1", "p3"}},
		{"no match is an empty array", "/products?q=laptop", []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runListCase(t, h, tc) })
	}

	t.Run("empty result encodes as [] on the wire", func(t *testing.T) {
		rec := get(h, "/products?q=laptop")
		if !strings.Contains(rec.Body.String(), `"items":[]`) {
			t.Errorf("body = %s", rec.Body)
		}
	})
}

// runListCase GETs tc.target from h and checks the status, Content-Type and
// the item IDs in order. It reports failures through t.
func runListCase(t *testing.T, h http.Handler, tc listCase) {
	rec := get(h, tc.target)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
	got := decode[listResponse](t, rec)
	if got.Items == nil {
		t.Fatal("items is null, want []")
	}
	if len(got.Items) != len(tc.wantIDs) {
		t.Fatalf("got %d items, want %d", len(got.Items), len(tc.wantIDs))
	}
	for i, id := range tc.wantIDs {
		assertItemID(t, got.Items, i, id)
	}
}

// assertItemID reports, through t, items[i].ID differing from want. The
// caller must make sure i is in range.
func assertItemID(t *testing.T, items []productDTO, i int, want string) {
	t.Helper()
	if items[i].ID != want {
		t.Errorf("items[%d].ID = %q, want %q", i, items[i].ID, want)
	}
}

// TestGetProduct checks GET /products/p1 returns the product as JSON.
// t is the test; it returns nothing.
func TestGetProduct(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	rec := get(h, "/products/p1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	p := decode[productDTO](t, rec)
	if p.PriceSatang != 189000 || !p.InStock || p.Name != "Wireless Headphones" {
		t.Errorf("unexpected product: %+v", p)
	}
}

// errorMappingCase is one row of TestErrorMapping.
type errorMappingCase struct {
	name       string
	target     string
	wantStatus int
	wantField  string // expected errors[0].field, if any
}

// TestErrorMapping checks that domain errors become the right status with a
// Problem Details body carrying the request ID. t is the test.
func TestErrorMapping(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)

	tests := []errorMappingCase{
		{"unknown product -> 404", "/products/nope", http.StatusNotFound, ""},
		{"bad boolean -> 400", "/products?in_stock=maybe", http.StatusBadRequest, ""},
		{"query too long -> 422", "/products?q=" + strings.Repeat("a", 101), http.StatusUnprocessableEntity, "query"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runErrorMappingCase(t, h, tc) })
	}
}

// runErrorMappingCase GETs tc.target from h and checks the problem response.
// It reports failures through t and returns nothing.
func runErrorMappingCase(t *testing.T, h http.Handler, tc errorMappingCase) {
	rec := get(h, tc.target)
	if rec.Code != tc.wantStatus {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.wantStatus, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	p := decode[problem](t, rec)
	if p.Status != tc.wantStatus {
		t.Errorf("body status = %d", p.Status)
	}
	if p.RequestID == "" || p.RequestID != rec.Header().Get("X-Request-ID") {
		t.Errorf("request_id %q does not match header %q", p.RequestID, rec.Header().Get("X-Request-ID"))
	}
	if tc.wantField != "" && (len(p.Errors) == 0 || p.Errors[0].Field != tc.wantField) {
		t.Errorf("errors = %+v, want first field %q", p.Errors, tc.wantField)
	}
}

// failingRepo embeds the Repository interface (composition) and overrides
// ONE method. Calling any other method would panic with a nil pointer, which
// is fine because the test never does.
type failingRepo struct {
	catalog.Repository
	err error
}

// Get ignores ctx and id and returns f.err.
func (f failingRepo) Get(ctx context.Context, id string) (catalog.Product, error) {
	return catalog.Product{}, f.err
}

// TestInternalErrorsDoNotLeak checks that an unknown error gives a generic
// 500 while the real text still reaches the log. t is the test.
func TestInternalErrorsDoNotLeak(t *testing.T) {
	secret := "pq: password authentication failed for user admin at 10.0.3.7:5432"
	h, logs := newHandler(failingRepo{err: errors.New(secret)}, time.Second)

	rec := get(h, "/products/p1")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "10.0.3.7") {
		t.Errorf("response leaked internal details: %s", rec.Body)
	}
	if !strings.Contains(logs.String(), "10.0.3.7") {
		t.Error("the real error must still be in the log for debugging")
	}
}

// blockingRepo's Search waits until the context ends, like a slow database query.
type blockingRepo struct {
	catalog.Repository
	observed chan error // receives the ctx error the repository saw
}

// Search blocks until ctx is done, sends ctx's error to b.observed and
// returns it.
func (b blockingRepo) Search(ctx context.Context, _ catalog.SearchParams) ([]catalog.Product, error) {
	<-ctx.Done()
	b.observed <- ctx.Err()
	return nil, ctx.Err()
}

// TestRequestTimeout checks that a slow repository gives 503 after the
// request deadline and sees DeadlineExceeded. t is the test.
func TestRequestTimeout(t *testing.T) {
	repo := blockingRepo{observed: make(chan error, 1)}
	h, _ := newHandler(repo, 50*time.Millisecond)

	start := time.Now()
	rec := get(h, "/products")
	elapsed := time.Since(start)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body: %s", rec.Code, rec.Body)
	}
	if elapsed > time.Second {
		t.Errorf("took %v, the 50ms timeout did not work", elapsed)
	}
	if err := <-repo.observed; !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("repository saw %v, want DeadlineExceeded", err)
	}
}

// TestClientDisconnectCancelsContext checks that a client giving up cancels
// the Repository's context. t is the test; it returns nothing.
//
// When the client disconnects, net/http cancels r.Context(); that cancellation
// travels through Service into the Repository without any code of ours.
func TestClientDisconnectCancelsContext(t *testing.T) {
	repo := blockingRepo{observed: make(chan error, 1)}
	h, _ := newHandler(repo, 10*time.Second) // long timeout: the CLIENT must be what cancels
	srv := httptest.NewServer(h)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/products", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := http.DefaultClient.Do(req); err == nil {
		_ = resp.Body.Close() // the test is already failing
		t.Fatal("expected the client to give up")
	}

	select {
	case got := <-repo.observed:
		assertCanceled(t, got)
	case <-time.After(2 * time.Second):
		t.Fatal("server never noticed the client had gone")
	}
}

// assertCanceled reports, through t, an err that is not context.Canceled.
func assertCanceled(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("repository saw %v, want Canceled", err)
	}
}

// TestRecoverer checks that a panic becomes a 500 without leaking its
// message, and that the log records both. t is the test.
func TestRecoverer(t *testing.T) {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	boom := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("kaboom: internal detail")
	})
	h := chain(boom, withRequestID, logging(logger), recoverer(logger))

	rec := get(h, "/")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "kaboom") {
		t.Errorf("panic message leaked to the client: %s", rec.Body)
	}
	if !strings.Contains(logs.String(), "kaboom") || !strings.Contains(logs.String(), `"status":500`) {
		t.Errorf("panic and 500 should be logged, logs: %s", logs)
	}
}

// TestRequestIDIsUniqueAndInContext checks that every request gets a new
// ID in header and context, and that a client-sent ID is ignored. t is the test.
func TestRequestIDIsUniqueAndInContext(t *testing.T) {
	var seen []string
	probe := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, RequestID(r.Context()))
	})
	h := withRequestID(probe)

	a, b := get(h, "/"), get(h, "/")
	ida, idb := a.Header().Get("X-Request-ID"), b.Header().Get("X-Request-ID")
	if ida == "" || ida == idb {
		t.Errorf("IDs must be non-empty and different: %q %q", ida, idb)
	}
	if len(seen) != 2 || seen[0] != ida || seen[1] != idb {
		t.Errorf("handler saw %v, headers said %q %q", seen, ida, idb)
	}

	// A client-supplied ID must be ignored (log injection).
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "evil\nfake log line")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if strings.Contains(rec.Header().Get("X-Request-ID"), "evil") {
		t.Error("client-supplied request ID was accepted")
	}
}

// TestHealth checks GET /healthz. t is the test; it returns nothing.
func TestHealth(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	rec := get(h, "/healthz")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("status = %d body = %s", rec.Code, rec.Body)
	}
}
