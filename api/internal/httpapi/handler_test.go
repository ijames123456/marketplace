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

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

func seededRepo() *catalog.MemoryRepository {
	return catalog.NewMemoryRepository(
		catalog.Product{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth", Price: 189000, Stock: 5},
		catalog.Product{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
		catalog.Product{ID: "p3", Name: "USB-C Charger", Description: "65W", Price: 99000, Stock: 12},
	)
}

// newHandler returns the full handler (middleware included) and a buffer
// holding everything that was logged.
func newHandler(repo catalog.Repository, timeout time.Duration) (http.Handler, *bytes.Buffer) {
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	return NewHandler(catalog.NewService(repo), logger, timeout), logs
}

func get(h http.Handler, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("body is not valid JSON: %v\nbody: %s", err, rec.Body.String())
	}
	return v
}

func TestListProducts(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)

	tests := []struct {
		name    string
		target  string
		wantIDs []string
	}{
		{"all", "/products", []string{"p1", "p2", "p3"}},
		{"search", "/products?q=charger", []string{"p3"}},
		{"in stock only", "/products?in_stock=true", []string{"p1", "p3"}},
		{"no match is an empty array", "/products?q=laptop", []string{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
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
				if got.Items[i].ID != id {
					t.Errorf("items[%d].ID = %q, want %q", i, got.Items[i].ID, id)
				}
			}
		})
	}

	t.Run("empty result encodes as [] on the wire", func(t *testing.T) {
		rec := get(h, "/products?q=laptop")
		if !strings.Contains(rec.Body.String(), `"items":[]`) {
			t.Errorf("body = %s", rec.Body)
		}
	})
}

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

func TestErrorMapping(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)

	tests := []struct {
		name       string
		target     string
		wantStatus int
		wantField  string // expected errors[0].field, if any
	}{
		{"unknown product -> 404", "/products/nope", http.StatusNotFound, ""},
		{"bad boolean -> 400", "/products?in_stock=maybe", http.StatusBadRequest, ""},
		{"query too long -> 422", "/products?q=" + strings.Repeat("a", 101), http.StatusUnprocessableEntity, "query"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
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
		})
	}
}

// failingRepo embeds the Repository interface (composition) and overrides
// ONE method. Calling any other method would panic with a nil pointer, which
// is fine because the test never does.
type failingRepo struct {
	catalog.Repository
	err error
}

func (f failingRepo) Get(ctx context.Context, id string) (catalog.Product, error) {
	return catalog.Product{}, f.err
}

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

func (b blockingRepo) Search(ctx context.Context, _ catalog.SearchParams) ([]catalog.Product, error) {
	<-ctx.Done()
	b.observed <- ctx.Err()
	return nil, ctx.Err()
}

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
		resp.Body.Close()
		t.Fatal("expected the client to give up")
	}

	select {
	case got := <-repo.observed:
		if !errors.Is(got, context.Canceled) {
			t.Errorf("repository saw %v, want Canceled", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server never noticed the client had gone")
	}
}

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

func TestHealth(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	rec := get(h, "/healthz")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("status = %d body = %s", rec.Code, rec.Body)
	}
}
