package catalog

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// newTestService returns a Service over a MemoryRepository seeded with p1
// (stock 5), p2 (stock 0) and p3 (stock 12). Each call returns fresh state.
func newTestService() *Service {
	return NewService(NewMemoryRepository(
		Product{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth, noise cancelling", Price: 189000, Stock: 5},
		Product{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
		Product{ID: "p3", Name: "USB-C Charger", Description: "65W fast charging", Price: 99000, Stock: 12},
	))
}

// TestGetProduct checks found, not found (through the %w wrap) and an empty
// id. t is the test; it returns nothing.
func TestGetProduct(t *testing.T) {
	svc := newTestService()
	ctx := context.Background()

	t.Run("found", func(t *testing.T) {
		p, err := svc.GetProduct(ctx, "p1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.Name != "Wireless Headphones" {
			t.Errorf("Name = %q, want %q", p.Name, "Wireless Headphones")
		}
	})

	t.Run("not found is detectable through the wrap", func(t *testing.T) {
		_, err := svc.GetProduct(ctx, "nope")
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("errors.Is(err, ErrNotFound) = false; err = %v", err)
		}
		want := `get product "nope": product not found`
		if err.Error() != want {
			t.Errorf("message = %q, want %q", err.Error(), want)
		}
	})

	t.Run("empty id is a validation error", func(t *testing.T) {
		_, err := svc.GetProduct(ctx, "   ")
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("expected *ValidationError, got %T: %v", err, err)
		}
		if ve.Fields[0].Field != "id" {
			t.Errorf("Field = %q, want %q", ve.Fields[0].Field, "id")
		}
	})
}

// searchProductsCase is one row of TestSearchProducts.
type searchProductsCase struct {
	name        string
	in          SearchInput
	wantIDs     []string
	wantNextAft string
}

// TestSearchProducts checks query matching, the in-stock filter and paging.
// t is the test; it returns nothing.
//
// Table-driven test: the idiomatic Go way to cover many cases.
func TestSearchProducts(t *testing.T) {
	svc := newTestService()

	tests := []searchProductsCase{
		{"empty query returns all", SearchInput{}, []string{"p1", "p2", "p3"}, ""},
		{"matches name case-insensitively", SearchInput{Query: "HEADPHONES"}, []string{"p1"}, ""},
		{"matches description", SearchInput{Query: "bluetooth"}, []string{"p1"}, ""},
		{"in-stock filter removes p2", SearchInput{InStockOnly: true}, []string{"p1", "p3"}, ""},
		{"no match returns empty, not nil", SearchInput{Query: "laptop"}, []string{}, ""},
		{"first page of 2 has a next page", SearchInput{Limit: 2}, []string{"p1", "p2"}, "p2"},
		{"second page is the last", SearchInput{Limit: 2, After: "p2"}, []string{"p3"}, ""},
		{"a page that exactly fills the limit has no next page", SearchInput{Limit: 3}, []string{"p1", "p2", "p3"}, ""},
		{"in-stock pages skip p2 without a short page", SearchInput{InStockOnly: true, Limit: 1}, []string{"p1"}, "p1"},
		{"in-stock second page", SearchInput{InStockOnly: true, Limit: 1, After: "p1"}, []string{"p3"}, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runSearchProductsCase(t, svc, tc) })
	}
}

// runSearchProductsCase runs tc.in through svc.SearchProducts and checks the
// item IDs (in order) and NextAfter. It reports failures through t.
func runSearchProductsCase(t *testing.T, svc *Service, tc searchProductsCase) {
	got, err := svc.SearchProducts(context.Background(), tc.in)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Items == nil {
		t.Fatal("Items is nil, want non-nil")
	}
	if len(got.Items) != len(tc.wantIDs) {
		t.Fatalf("got %d products, want %d", len(got.Items), len(tc.wantIDs))
	}
	for i, id := range tc.wantIDs {
		assertItemID(t, got.Items, i, id)
	}
	if got.NextAfter != tc.wantNextAft {
		t.Errorf("NextAfter = %q, want %q", got.NextAfter, tc.wantNextAft)
	}
}

// assertItemID reports an error through t unless items[i].ID equals want.
// The caller must make sure i is in range.
func assertItemID(t *testing.T, items []Product, i int, want string) {
	t.Helper()
	if items[i].ID != want {
		t.Errorf("Items[%d].ID = %q, want %q", i, items[i].ID, want)
	}
}

// TestSearchProductsRejectsBadLimit checks that limits outside 1..MaxPageSize
// are a ValidationError on "limit" and that MaxPageSize itself is accepted.
// t is the test; it returns nothing.
func TestSearchProductsRejectsBadLimit(t *testing.T) {
	svc := newTestService()
	for _, limit := range []int{-1, MaxPageSize + 1} {
		assertLimitRejected(t, svc, limit)
	}
	// The boundary itself is fine.
	if _, err := svc.SearchProducts(context.Background(), SearchInput{Limit: MaxPageSize}); err != nil {
		t.Errorf("limit %d: %v", MaxPageSize, err)
	}
}

// assertLimitRejected reports an error through t unless searching svc with
// limit fails with a *ValidationError whose first field is "limit".
func assertLimitRejected(t *testing.T, svc *Service, limit int) {
	t.Helper()
	_, err := svc.SearchProducts(context.Background(), SearchInput{Limit: limit})
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Fields[0].Field != "limit" {
		t.Errorf("limit %d: err = %v, want a ValidationError on \"limit\"", limit, err)
	}
}

// TestSearchProductsRejectsBadPriceRange checks which field a bad range names.
// t is the test; it returns nothing.
func TestSearchProductsRejectsBadPriceRange(t *testing.T) {
	svc := newTestService()
	cases := []struct {
		name  string
		in    SearchInput
		field string
	}{
		{"negative minimum", SearchInput{MinPrice: -1}, "min_price"},
		{"maximum above any price", SearchInput{MaxPrice: MaxPrice + 1}, "max_price"},
		{"empty range", SearchInput{MinPrice: 200, MaxPrice: 100}, "min_price"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { assertSearchRejects(t, svc, tc.in, tc.field) })
	}
}

// assertSearchRejects searches svc with in and reports through t unless the
// error is a *ValidationError whose first field is field.
func assertSearchRejects(t *testing.T, svc *Service, in SearchInput, field string) {
	t.Helper()
	_, err := svc.SearchProducts(context.Background(), in)
	var invalid *ValidationError
	if !errors.As(err, &invalid) || len(invalid.Fields) == 0 || invalid.Fields[0].Field != field {
		t.Errorf("error = %v, want a ValidationError on %q", err, field)
	}
}

// TestAddProductValidation checks that a product breaking three rules
// returns one *ValidationError with three fields. t is the test.
func TestAddProductValidation(t *testing.T) {
	svc := newTestService()
	_, err := svc.AddProduct(context.Background(), NewProduct{Name: " ", Price: 0, Stock: -1})

	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("expected *ValidationError, got %v", err)
	}
	if len(ve.Fields) != 3 {
		t.Errorf("got %d field errors, want 3: %v", len(ve.Fields), ve)
	}
}

// TestAddProductAssignsIDAndTrims checks that AddProduct trims text, uses
// the ID from s.newID and stores what it returns. t is the test.
func TestAddProductAssignsIDAndTrims(t *testing.T) {
	repo := NewMemoryRepository()
	svc := NewService(repo)
	svc.newID = func() (string, error) { return "fixed-id", nil }

	got, err := svc.AddProduct(context.Background(), NewProduct{Name: "  Lamp ", Description: " warm ", Price: 5000, Stock: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := Product{ID: "fixed-id", Name: "Lamp", Description: "warm", Price: 5000, Stock: 2}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	stored, err := repo.Get(context.Background(), "fixed-id")
	if err != nil || stored != want {
		t.Errorf("stored %+v, err %v", stored, err)
	}
}

// TestAddProductInvalidStoresNothing checks that invalid input returns a
// *ValidationError and leaves the repository empty. t is the test.
func TestAddProductInvalidStoresNothing(t *testing.T) {
	repo := NewMemoryRepository()
	svc := NewService(repo)
	_, err := svc.AddProduct(context.Background(), NewProduct{Name: "", Price: 0})
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v, want *ValidationError", err)
	}
	if all, _ := repo.Search(context.Background(), SearchParams{Limit: 10}); len(all) != 0 {
		t.Errorf("stored %d products, want 0", len(all))
	}
}

// TestSearchQueryLengthCountsCharacters checks the 100-character query limit
// with Thai text. t is the test; it returns nothing.
//
// The limit is documented in CHARACTERS. A Thai query of 60 characters is 180
// bytes and must still be accepted; 101 Thai characters must not.
func TestSearchQueryLengthCountsCharacters(t *testing.T) {
	svc := newTestService()
	// thai returns n Thai characters (3 bytes each in UTF-8).
	thai := func(n int) string { return strings.Repeat("ก", n) }

	if _, err := svc.SearchProducts(context.Background(), SearchInput{Query: thai(60)}); err != nil {
		t.Errorf("60 Thai characters (180 bytes) rejected: %v", err)
	}
	if _, err := svc.SearchProducts(context.Background(), SearchInput{Query: thai(100)}); err != nil {
		t.Errorf("100 characters rejected: %v", err)
	}
	var ve *ValidationError
	if _, err := svc.SearchProducts(context.Background(), SearchInput{Query: thai(101)}); !errors.As(err, &ve) {
		t.Errorf("101 characters: err = %v, want ValidationError", err)
	}
}

// TestAddProductOnceRejects checks the guards that run before any storage: an
// empty owner is a wiring bug, a bad key is the client's.
func TestAddProductOnceRejects(t *testing.T) {
	svc := NewService(NewMemoryRepository())
	in := NewProduct{Name: "x", Price: 1}

	if _, _, err := svc.AddProductOnce(context.Background(), "", "k", in); err == nil || errors.Is(err, ErrInvalidIdempotencyKey) {
		t.Errorf("empty owner: err = %v, want an internal error", err)
	}
	if _, _, err := svc.AddProductOnce(context.Background(), "u", "", in); !errors.Is(err, ErrInvalidIdempotencyKey) {
		t.Errorf("empty key: err = %v, want ErrInvalidIdempotencyKey", err)
	}
}
