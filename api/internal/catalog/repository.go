package catalog

import "context"

// Repository is defined here, by the package that USES it, not by the
// package that implements it. Any type with these methods satisfies it
// automatically: there is no "implements" keyword in Go.
//
// The in-memory version below is used now; a PostgreSQL version arrives
// in a later lesson without changing Service.
type Repository interface {
	// Get returns the product with the given id, or ErrNotFound.
	Get(ctx context.Context, id string) (Product, error)
	// Search returns one page of products selected by p, ordered by ID. The
	// slice is never nil; a Limit below 1 is an error.
	Search(ctx context.Context, p SearchParams) ([]Product, error)
	// Save inserts p, or replaces the stored product with the same ID (upsert).
	// It returns only storage or context errors.
	Save(ctx context.Context, p Product) error
	// ReserveStock subtracts qty from the stock and returns the updated
	// product. Check and subtraction are ONE atomic step: that is why this is a
	// Repository method and not Get followed by Save in the Service.
	// It returns ErrNotFound or ErrInsufficientStock and then changes nothing.
	ReserveStock(ctx context.Context, id string, qty int) (Product, error)
	// ReserveMany reserves every item or none of them. It returns ErrNotFound
	// or ErrInsufficientStock and then no stock has changed.
	ReserveMany(ctx context.Context, items []Reservation) error
	// CreateOnce stores p and remembers k, in ONE atomic step. While k is live
	// (before its ExpiresAt) a call with the same Owner and Key stores nothing
	// and returns the product as it was first stored, or
	// ErrIdempotencyKeyReused if the Fingerprint differs. Concurrent calls
	// with one key store one product. A failed call remembers nothing.
	CreateOnce(ctx context.Context, p Product, k IdempotencyKey) (Product, error)
}

// Reservation asks for Qty units of one product.
type Reservation struct {
	ID  string
	Qty int
}

// SearchParams selects one page of products using KEYSET pagination: results
// are ordered by ID and a page starts right after the last ID the caller saw.
// Unlike OFFSET, the database jumps straight to that position through the
// primary-key index, and a row inserted or deleted elsewhere cannot make
// the next page repeat or skip products.
type SearchParams struct {
	Query       string // case-insensitive text in name or description; "" matches all
	InStockOnly bool   // only products with stock > 0
	MinPrice    Money  // inclusive; 0 = no lower bound
	MaxPrice    Money  // inclusive; 0 = no upper bound
	AfterID     string // "" = from the start; otherwise only products with ID > AfterID
	Limit       int    // maximum rows to return; must be >= 1
}
