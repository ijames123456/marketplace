package catalog

import (
	"context"
	"errors"
	"fmt"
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
