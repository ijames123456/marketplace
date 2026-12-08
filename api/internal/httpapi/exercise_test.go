package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestUnknownRouteAndWrongMethodUseProblemDetails(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	tests := []struct {
		method, path string
		status       int
		allow        string
	}{
		{http.MethodGet, "/nothing", http.StatusNotFound, ""},
		{http.MethodDelete, "/products", http.StatusMethodNotAllowed, "GET, HEAD, POST"},
		{http.MethodPost, "/products/p1", http.StatusMethodNotAllowed, "GET, HEAD"},
	}
	for _, tc := range tests {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.status || rec.Header().Get("Content-Type") != "application/problem+json" ||
			rec.Header().Get("Allow") != tc.allow {
			t.Errorf("%s %s: status %d, Content-Type %q, Allow %q", tc.method, tc.path,
				rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Allow"))
		}
	}
	if rec := get(h, "/products/p1"); rec.Code != http.StatusOK {
		t.Errorf("GET /products/p1 = %d", rec.Code)
	}
}

func TestCreateProductPriceUpperBound(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	for price, want := range map[string]int{"100000000": http.StatusCreated, "100000001": http.StatusUnprocessableEntity} {
		rec := post(h, "/products", "application/json", `{"name":"x","price_satang":`+price+`}`)
		if rec.Code != want {
			t.Errorf("price %s: status %d, want %d", price, rec.Code, want)
		}
		if want == http.StatusUnprocessableEntity && !strings.Contains(rec.Body.String(), `"field":"price_satang"`) {
			t.Errorf("body does not name price_satang: %s", rec.Body.String())
		}
	}
}

func TestDecodeCursorLengthLimit(t *testing.T) {
	if _, err := decodeCursor(encodeCursor(strings.Repeat("a", 64))); err != nil {
		t.Errorf("64 bytes: %v", err)
	}
	if _, err := decodeCursor(encodeCursor(strings.Repeat("a", 65))); !errors.Is(err, errBadCursor) {
		t.Errorf("65 bytes: err = %v, want errBadCursor", err)
	}
}
