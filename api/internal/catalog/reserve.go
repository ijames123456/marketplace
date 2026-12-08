package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
)

// ErrInsufficientStock lets callers tell "sold out" apart from a failure.
var ErrInsufficientStock = errors.New("insufficient stock")

// ReserveStock takes qty units of a product out of stock. It is safe under
// concurrency because the Repository checks and subtracts in one step.
//
// id names the product and qty is the number of units (must be > 0). It
// returns the product with its new stock, a *ValidationError for a bad qty, or
// a wrapped ErrNotFound / ErrInsufficientStock (and then nothing changed).
func (s *Service) ReserveStock(ctx context.Context, id string, qty int) (Product, error) {
	if qty <= 0 {
		return Product{}, &ValidationError{Fields: []FieldError{{Field: "qty", Message: "must be greater than 0"}}}
	}
	p, err := s.repo.ReserveStock(ctx, id, qty)
	if err != nil {
		return Product{}, fmt.Errorf("reserve %d of %q: %w", qty, id, err)
	}
	return p, nil
}

// ReserveMany takes every item out of stock, or none of them (a cart).
//
// items must not be empty and every Qty must be > 0. It returns a
// *ValidationError for bad input, a wrapped ErrNotFound / ErrInsufficientStock
// (and then nothing changed) or storage error, or nil.
func (s *Service) ReserveMany(ctx context.Context, items []Reservation) error {
	if len(items) == 0 {
		return &ValidationError{Fields: []FieldError{{Field: "items", Message: "must not be empty"}}}
	}
	if slices.ContainsFunc(items, hasNoQty) {
		return &ValidationError{Fields: []FieldError{{Field: "qty", Message: "must be greater than 0"}}}
	}
	if err := s.repo.ReserveMany(ctx, items); err != nil {
		return fmt.Errorf("reserve many: %w", err)
	}
	return nil
}

// hasNoQty reports whether it asks for fewer than one unit.
func hasNoQty(it Reservation) bool {
	return it.Qty <= 0
}
