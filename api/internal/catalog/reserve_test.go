package catalog

import (
	"context"
	"errors"
	"testing"
)

// reserveStockCase is one row of TestReserveStock.
type reserveStockCase struct {
	name      string
	id        string
	qty       int
	wantStock int
	wantErr   error
	wantValid bool
}

// TestReserveStock checks Service.ReserveStock against the three seeded
// products: success, exact stock, too many, unknown ID and invalid qty.
// t is the test; it returns nothing.
func TestReserveStock(t *testing.T) {
	tests := []reserveStockCase{
		{"reserves and decrements", "p1", 2, 3, nil, false},
		{"exact remaining stock", "p1", 5, 0, nil, false},
		{"too many", "p1", 6, 0, ErrInsufficientStock, false},
		{"unknown product", "zzz", 1, 0, ErrNotFound, false},
		{"zero qty", "p1", 0, 0, nil, true},
		{"negative qty", "p1", -1, 0, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runReserveStockCase(t, tc) })
	}
}

// runReserveStockCase reserves tc.qty of tc.id on a fresh Service and checks
// the outcome that tc expects. It reports failures through t and returns nothing.
func runReserveStockCase(t *testing.T, tc reserveStockCase) {
	ctx := context.Background()
	svc := newTestService() // fresh state for every case
	p, err := svc.ReserveStock(ctx, tc.id, tc.qty)
	switch {
	case tc.wantValid:
		assertValidationError(t, err)
	case tc.wantErr != nil:
		assertErrorIs(t, err, tc.wantErr)
	default:
		assertReserved(t, svc, tc, p, err)
	}
}

// assertValidationError fails t unless err is (or wraps) a *ValidationError.
func assertValidationError(t *testing.T, err error) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("want *ValidationError, got %v", err)
	}
}

// assertErrorIs fails t unless errors.Is(err, want).
func assertErrorIs(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("want %v, got %v", want, err)
	}
}

// assertReserved checks a successful reservation: err must be nil, and both
// the returned product p and the product now stored in svc must have
// tc.wantStock units. It reports failures through t and returns nothing.
func assertReserved(t *testing.T, svc *Service, tc reserveStockCase, p Product, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	stored, err := svc.GetProduct(context.Background(), tc.id)
	if err != nil {
		t.Fatalf("get after reserve: %v", err)
	}
	if p.Stock != tc.wantStock || stored.Stock != tc.wantStock {
		t.Errorf("returned %d, stored %d, want %d", p.Stock, stored.Stock, tc.wantStock)
	}
}
