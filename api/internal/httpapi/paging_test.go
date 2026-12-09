package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// listBody is the JSON body of GET /products as these tests decode it.
type listBody struct {
	Items      []productDTO `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

// TestListPagination walks two pages and checks the opaque cursor and the
// null next_cursor on the last page. t is the test; it returns nothing.
func TestListPagination(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)

	first := get(h, "/products?limit=2")
	if first.Code != http.StatusOK {
		t.Fatalf("status %d: %s", first.Code, first.Body)
	}
	p1 := decode[listBody](t, first)
	if len(p1.Items) != 2 || p1.Items[0].ID != "p1" || p1.Items[1].ID != "p2" {
		t.Fatalf("page 1 = %+v", p1.Items)
	}
	if p1.NextCursor == nil || *p1.NextCursor == "" {
		t.Fatal("page 1 must have a next_cursor")
	}
	if *p1.NextCursor == "p2" {
		t.Error("cursor must be opaque, not the raw id")
	}

	second := get(h, "/products?limit=2&cursor="+*p1.NextCursor)
	p2 := decode[listBody](t, second)
	if len(p2.Items) != 1 || p2.Items[0].ID != "p3" {
		t.Fatalf("page 2 = %+v", p2.Items)
	}
	if p2.NextCursor != nil {
		t.Errorf("last page: next_cursor = %q, want null", *p2.NextCursor)
	}
	if !strings.Contains(second.Body.String(), `"next_cursor":null`) {
		t.Errorf("the field must be present and null, body: %s", second.Body)
	}
}

// TestListPaginationWithFilter checks that in_stock is applied before the
// limit across pages. t is the test; it returns nothing.
func TestListPaginationWithFilter(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	p1 := decode[listBody](t, get(h, "/products?in_stock=true&limit=1"))
	if len(p1.Items) != 1 || p1.Items[0].ID != "p1" || p1.NextCursor == nil {
		t.Fatalf("page 1 = %+v next %v", p1.Items, p1.NextCursor)
	}
	p2 := decode[listBody](t, get(h, "/products?in_stock=true&limit=1&cursor="+*p1.NextCursor))
	// p2 is out of stock: the page is still full (p3) instead of empty.
	if len(p2.Items) != 1 || p2.Items[0].ID != "p3" || p2.NextCursor != nil {
		t.Fatalf("page 2 = %+v next %v", p2.Items, p2.NextCursor)
	}
}

// pagingInputCase is one row of TestListPaginationBadInput.
type pagingInputCase struct {
	name      string
	target    string
	want      int
	wantField string
}

// TestListPriceFilter checks that the price filter is applied before the limit
// across pages. t is the test; it returns nothing.
func TestListPriceFilter(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	first := decode[listBody](t, get(h, "/products?max_price_satang=100000&limit=1"))
	if len(first.Items) != 1 || first.Items[0].ID != "p2" || first.NextCursor == nil {
		t.Fatalf("page 1 = %+v next %v", first.Items, first.NextCursor)
	}
	second := decode[listBody](t, get(h, "/products?max_price_satang=100000&limit=1&cursor="+*first.NextCursor))
	if len(second.Items) != 1 || second.Items[0].ID != "p3" || second.NextCursor != nil {
		t.Fatalf("page 2 = %+v next %v", second.Items, second.NextCursor)
	}
}

// TestListPaginationBadInput checks the status (and the field named in a 422)
// for bad limit and cursor values. t is the test; it returns nothing.
func TestListPaginationBadInput(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	tests := []pagingInputCase{
		{"limit not a number", "/products?limit=abc", 400, ""},
		{"limit zero", "/products?limit=0", 422, "limit"},
		{"limit negative", "/products?limit=-5", 422, "limit"},
		{"limit over the maximum", "/products?limit=101", 422, "limit"},
		{"limit at the maximum", "/products?limit=100", 200, ""},
		{"price not a number", "/products?max_price_satang=abc", 400, ""},
		{"price zero", "/products?max_price_satang=0", 422, "max_price_satang"},
		{"price above any product", "/products?min_price_satang=100000001", 422, "min_price_satang"},
		{"maximum above any product", "/products?max_price_satang=100000001", 422, "max_price_satang"},
		{"empty price range", "/products?min_price_satang=200000&max_price_satang=100000", 422, "min_price_satang"},
		{"cursor not base64", "/products?cursor=!!!", 400, ""},
		{"cursor decodes to nothing", "/products?cursor=", 200, ""}, // empty = first page
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runPagingInputCase(t, h, tc) })
	}
}

// runPagingInputCase GETs tc.target from h and checks the status and, when
// tc.wantField is set, the first field of the problem. It reports through t.
func runPagingInputCase(t *testing.T, h http.Handler, tc pagingInputCase) {
	rec := get(h, tc.target)
	if rec.Code != tc.want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.want, rec.Body)
	}
	if tc.wantField != "" {
		assertFirstErrorField(t, rec, tc.wantField)
	}
}

// assertFirstErrorField decodes rec as a problem and reports, through t, a
// missing errors list or a first field other than want.
func assertFirstErrorField(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	p := decode[problem](t, rec)
	if len(p.Errors) == 0 || p.Errors[0].Field != want {
		t.Errorf("errors = %+v, want field %q", p.Errors, want)
	}
}
