package cart_test

import (
	"context"
	"errors"
	"testing"

	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// newService returns a cart Service over memory storage, with p1 (price 100,
// stock 5), p2 (sold out) and p3 (price 7, stock 200).
func newService() *cart.Service {
	products := catalog.NewService(catalog.NewMemoryRepository(
		catalog.Product{ID: "p1", Name: "a", Price: 100, Stock: 5},
		catalog.Product{ID: "p2", Name: "b", Price: 50, Stock: 0},
		catalog.Product{ID: "p3", Name: "c", Price: 7, Stock: 200},
	))
	return cart.NewService(cart.NewMemoryRepository(), products)
}

// TestSetQuantityRules checks every refusal and that it leaves the cart empty.
func TestSetQuantityRules(t *testing.T) {
	var invalid *catalog.ValidationError
	isInvalid := func(err error) bool { return errors.As(err, &invalid) }
	isMissing := func(err error) bool { return errors.Is(err, catalog.ErrNotFound) }
	isShort := func(err error) bool { return errors.Is(err, catalog.ErrInsufficientStock) }

	tests := []struct {
		name     string
		product  string
		quantity int
		want     func(error) bool
	}{
		{"zero", "p1", 0, isInvalid},
		{"negative", "p1", -1, isInvalid},
		{"over the maximum", "p3", cart.MaxQuantity + 1, isInvalid},
		{"unknown product", "nope", 1, isMissing},
		{"more than the stock", "p1", 6, isShort},
		{"sold out", "p2", 1, isShort},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := newService()
			_, err := s.SetQuantity(context.Background(), "u", tc.product, tc.quantity)
			if !tc.want(err) {
				t.Errorf("SetQuantity error = %v", err)
			}
			assertEmpty(t, s)
		})
	}
}

// assertEmpty fails t unless the cart of user "u" has no lines.
func assertEmpty(t *testing.T, s *cart.Service) {
	t.Helper()
	c, err := s.View(context.Background(), "u")
	if err != nil || len(c.Lines) != 0 {
		t.Errorf("View = %v, %v; want an empty cart", c.Lines, err)
	}
}

// TestTotalsAndTrimmedIDs sets quantities twice and checks the sums, then
// removes with a padded ID.
func TestTotalsAndTrimmedIDs(t *testing.T) {
	s := newService()
	mustSet(t, s, " p1 ", 5)
	mustSet(t, s, "p1", 2)
	c := mustSet(t, s, "p3", 3)
	if len(c.Lines) != 2 || c.Lines[0].Subtotal() != 200 || c.Total() != 221 {
		t.Errorf("cart = %+v, total %d; want 2 lines and total 221", c.Lines, c.Total())
	}
	c, err := s.Remove(context.Background(), "u", " p1 ")
	if err != nil || len(c.Lines) != 1 {
		t.Errorf("Remove = %v, %v; want one line left", c.Lines, err)
	}
}

// mustSet calls SetQuantity for user "u" and returns the cart, or stops t.
func mustSet(t *testing.T, s *cart.Service, productID string, quantity int) cart.Cart {
	t.Helper()
	c, err := s.SetQuantity(context.Background(), "u", productID, quantity)
	if err != nil {
		t.Fatalf("SetQuantity: %v", err)
	}
	return c
}

// TestEmptyUserIsRefused checks that no use case works without an owner.
func TestEmptyUserIsRefused(t *testing.T) {
	s := newService()
	ctx := context.Background()
	_, viewErr := s.View(ctx, "")
	_, setErr := s.SetQuantity(ctx, "", "p1", 1)
	_, removeErr := s.Remove(ctx, "", "p1")
	if viewErr == nil || setErr == nil || removeErr == nil {
		t.Errorf("errors = %v, %v, %v; want all non-nil", viewErr, setErr, removeErr)
	}
}
