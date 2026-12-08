package httpapi

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

type listBody struct {
	Items      []productDTO `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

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

func TestListPaginationBadInput(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	tests := []struct {
		name      string
		target    string
		want      int
		wantField string
	}{
		{"limit not a number", "/products?limit=abc", 400, ""},
		{"limit zero", "/products?limit=0", 422, "limit"},
		{"limit negative", "/products?limit=-5", 422, "limit"},
		{"limit over the maximum", "/products?limit=101", 422, "limit"},
		{"limit at the maximum", "/products?limit=100", 200, ""},
		{"cursor not base64", "/products?cursor=!!!", 400, ""},
		{"cursor decodes to nothing", "/products?cursor=", 200, ""}, // empty = first page
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := get(h, tc.target)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body: %s", rec.Code, tc.want, rec.Body)
			}
			if tc.wantField != "" {
				p := decode[problem](t, rec)
				if len(p.Errors) == 0 || p.Errors[0].Field != tc.wantField {
					t.Errorf("errors = %+v, want field %q", p.Errors, tc.wantField)
				}
			}
		})
	}
}

func TestCursorRoundTrip(t *testing.T) {
	for _, id := range []string{"p1", "p_5bdaf80c6c1b4c677871ef3790c63122", "ก-ไทย"} {
		got, err := decodeCursor(encodeCursor(id))
		if err != nil || got != id {
			t.Errorf("round trip of %q = %q, %v", id, got, err)
		}
	}
}
