package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fallbackCase is one row of TestUnknownRouteAndWrongMethodUseProblemDetails.
type fallbackCase struct {
	method, path string
	status       int
	allow        string
}

// TestUnknownRouteAndWrongMethodUseProblemDetails checks that 404 and 405
// use Problem Details and that 405 lists the allowed methods. t is the test.
func TestUnknownRouteAndWrongMethodUseProblemDetails(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	tests := []fallbackCase{
		{http.MethodGet, "/nothing", http.StatusNotFound, ""},
		{http.MethodDelete, "/products", http.StatusMethodNotAllowed, "GET, HEAD, POST"},
		{http.MethodPost, "/products/p1", http.StatusMethodNotAllowed, "GET, HEAD"},
	}
	for _, tc := range tests {
		checkFallback(t, h, tc)
	}
	if rec := get(h, "/products/p1"); rec.Code != http.StatusOK {
		t.Errorf("GET /products/p1 = %d", rec.Code)
	}
}

// checkFallback sends tc's request to h and reports, through t, a wrong
// status, Content-Type or Allow header.
func checkFallback(t *testing.T, h http.Handler, tc fallbackCase) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
	if rec.Code != tc.status || rec.Header().Get("Content-Type") != "application/problem+json" ||
		rec.Header().Get("Allow") != tc.allow {
		t.Errorf("%s %s: status %d, Content-Type %q, Allow %q", tc.method, tc.path,
			rec.Code, rec.Header().Get("Content-Type"), rec.Header().Get("Allow"))
	}
}

// TestCreateProductPriceUpperBound checks that MaxPrice is accepted and one
// satang more is a 422 naming price_satang. t is the test.
func TestCreateProductPriceUpperBound(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	for price, want := range map[string]int{"100000000": http.StatusCreated, "100000001": http.StatusUnprocessableEntity} {
		checkPrice(t, h, price, want)
	}
}

// checkPrice creates a product with the raw JSON number price and reports,
// through t, a status other than want, or a 422 that does not name
// price_satang.
func checkPrice(t *testing.T, h http.Handler, price string, want int) {
	t.Helper()
	rec := post(h, "/products", "application/json", `{"name":"x","price_satang":`+price+`}`)
	if rec.Code != want {
		t.Errorf("price %s: status %d, want %d", price, rec.Code, want)
	}
	if want == http.StatusUnprocessableEntity && !strings.Contains(rec.Body.String(), `"field":"price_satang"`) {
		t.Errorf("body does not name price_satang: %s", rec.Body.String())
	}
}

// TestDecodeCursorLengthLimit checks that a 64-byte cursor ID is accepted and
// a 65-byte one is errBadCursor. t is the test; it returns nothing.
func TestDecodeCursorLengthLimit(t *testing.T) {
	if _, err := decodeCursor(encodeCursor(strings.Repeat("a", 64))); err != nil {
		t.Errorf("64 bytes: %v", err)
	}
	if _, err := decodeCursor(encodeCursor(strings.Repeat("a", 65))); !errors.Is(err, errBadCursor) {
		t.Errorf("65 bytes: err = %v, want errBadCursor", err)
	}
}
