package cart

import (
	"context"
	"errors"
)

// MaxLines is the most different products one cart may hold.
const MaxLines = 20

// ErrCartFull means a new line would take a cart past MaxLines.
var ErrCartFull = errors.New("cart is full")

// Item is a cart line as it is stored: no name and no price.
type Item struct {
	ProductID string
	Quantity  int
}

// Repository stores carts. It is declared here, by its user. Every method takes
// the owner's ID, so no call can reach a cart without saying whose it is.
type Repository interface {
	// Items returns the user's lines in the order they were first added.
	// The slice is never nil.
	Items(ctx context.Context, userID string) ([]Item, error)
	// SetItem adds the line, or replaces its quantity, in ONE atomic step. A
	// replaced line keeps its position. Storage that knows the product is gone
	// returns catalog.ErrNotFound. A new line in a cart that already holds
	// MaxLines returns ErrCartFull; the count and the write are part of the same
	// atomic step.
	SetItem(ctx context.Context, userID string, item Item) error
	// RemoveItem deletes a line. A line that is not there is not an error.
	RemoveItem(ctx context.Context, userID, productID string) error
}
