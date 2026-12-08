package catalog

import "context"

// Repository is defined here, by the package that USES it, not by the
// package that implements it. Any type with these methods satisfies it
// automatically: there is no "implements" keyword in Go.
//
// The in-memory version below is used now; a PostgreSQL version arrives
// in a later lesson without changing Service.
type Repository interface {
	Get(ctx context.Context, id string) (Product, error)
	Search(ctx context.Context, p SearchParams) ([]Product, error)
	Save(ctx context.Context, p Product) error
}

// SearchParams selects one page of products using KEYSET pagination: results
// are ordered by ID and a page starts right after the last ID the caller saw.
// Unlike OFFSET, the database jumps straight to that position through the
// primary-key index, and a row inserted or deleted elsewhere cannot make
// the next page repeat or skip products.
type SearchParams struct {
	Query       string // case-insensitive text in name or description; "" matches all
	InStockOnly bool   // only products with stock > 0
	AfterID     string // "" = from the start; otherwise only products with ID > AfterID
	Limit       int    // maximum rows to return; must be >= 1
}
