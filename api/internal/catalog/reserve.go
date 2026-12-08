package catalog

import (
	"context"
	"errors"
	"fmt"
)

// ErrInsufficientStock lets callers tell "sold out" apart from a failure.
var ErrInsufficientStock = errors.New("insufficient stock")

// ReserveStock takes qty units of a product out of stock.
//
// NOT safe under concurrency: two requests can both pass the check between
// Get and Save and oversell. Do not expose it over HTTP or MCP until the
// decrement is atomic in the Repository (planned for W3).
func (s *Service) ReserveStock(ctx context.Context, id string, qty int) (Product, error) {
	if qty <= 0 {
		return Product{}, &ValidationError{Fields: []FieldError{{Field: "qty", Message: "must be greater than 0"}}}
	}
	p, err := s.repo.Get(ctx, id)
	if err != nil {
		return Product{}, fmt.Errorf("reserve %q: %w", id, err)
	}
	if p.Stock < qty {
		return Product{}, fmt.Errorf("reserve %d of %q (have %d): %w", qty, id, p.Stock, ErrInsufficientStock)
	}
	p.Stock -= qty
	if err := s.repo.Save(ctx, p); err != nil {
		return Product{}, fmt.Errorf("reserve %q: %w", id, err)
	}
	return p, nil
}
