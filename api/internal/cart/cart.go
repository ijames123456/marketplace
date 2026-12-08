// Package cart holds the shopping cart domain: what a user plans to buy.
// It may use catalog, but knows nothing about HTTP, the database or auth: the
// caller says whose cart it is with a plain user ID.
package cart

import "github.com/ijames123456/marketplace/api/internal/catalog"

// MaxQuantity is the most units one cart line may hold. It catches typos and
// keeps totals far from int64 overflow.
const MaxQuantity = 99

// Line is one product in a cart. The product is read when the cart is viewed,
// so the price is always the current one: a cart stores no price.
type Line struct {
	Product  catalog.Product
	Quantity int
}

// Subtotal takes no arguments and returns the current price times Quantity.
func (l Line) Subtotal() catalog.Money { return l.Product.Price * catalog.Money(l.Quantity) }

// Cart is the cart of one user, lines in the order they were first added.
type Cart struct {
	Lines []Line
}

// Total takes no arguments and returns the sum of the subtotals.
func (c Cart) Total() catalog.Money {
	var total catalog.Money
	for _, l := range c.Lines {
		total += l.Subtotal()
	}
	return total
}
