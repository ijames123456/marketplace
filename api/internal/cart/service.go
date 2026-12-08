package cart

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// ProductReader is the one thing the cart needs from the catalog. It is
// satisfied by *catalog.Service, so the catalog rules are not bypassed.
type ProductReader interface {
	// GetProduct returns the product, or an error wrapping catalog.ErrNotFound.
	GetProduct(ctx context.Context, id string) (catalog.Product, error)
}

// Service holds the cart use cases.
type Service struct {
	repo     Repository
	products ProductReader
}

// NewService returns a Service that stores carts in repo and reads products
// from products.
func NewService(repo Repository, products ProductReader) *Service {
	return &Service{repo: repo, products: products}
}

// errNoUser means a caller forgot to authenticate: a bug, not bad input.
var errNoUser = errors.New("cart: empty user ID")

// View returns the cart of userID with current product data, or a wrapped
// Repository or catalog error.
func (s *Service) View(ctx context.Context, userID string) (Cart, error) {
	if userID == "" {
		return Cart{}, errNoUser
	}
	items, err := s.repo.Items(ctx, userID)
	if err != nil {
		return Cart{}, fmt.Errorf("read cart: %w", err)
	}
	c := Cart{Lines: []Line{}}
	// One read per line. Simple, and good enough while carts are small.
	for i := 0; err == nil && i < len(items); i++ {
		c.Lines, err = s.appendLine(ctx, c.Lines, items[i])
	}
	if err != nil {
		return Cart{}, err
	}
	return c, nil
}

// appendLine returns lines with the line for item added. A product that no
// longer exists is skipped. It returns any other catalog error, wrapped.
func (s *Service) appendLine(ctx context.Context, lines []Line, item Item) ([]Line, error) {
	p, err := s.products.GetProduct(ctx, item.ProductID)
	if errors.Is(err, catalog.ErrNotFound) {
		return lines, nil
	}
	if err != nil {
		return lines, fmt.Errorf("read cart line: %w", err)
	}
	return append(lines, Line{Product: p, Quantity: item.Quantity}), nil
}

// SetQuantity makes the cart of userID hold exactly quantity units of the
// product and returns the new cart. Repeating the call changes nothing more.
//
// The stock check is advisory: a cart reserves nothing, so stock can fall
// afterwards. Only checkout may take stock, with an atomic reservation.
//
// It returns a *catalog.ValidationError for a quantity outside
// 1..MaxQuantity, a wrapped catalog.ErrNotFound or
// catalog.ErrInsufficientStock, or a wrapped Repository error.
func (s *Service) SetQuantity(ctx context.Context, userID, productID string, quantity int) (Cart, error) {
	if userID == "" {
		return Cart{}, errNoUser
	}
	if quantity < 1 || quantity > MaxQuantity {
		return Cart{}, &catalog.ValidationError{Fields: []catalog.FieldError{
			{Field: "quantity", Message: fmt.Sprintf("must be between 1 and %d", MaxQuantity)}}}
	}
	p, err := s.products.GetProduct(ctx, productID)
	if err != nil {
		return Cart{}, err
	}
	if quantity > p.Stock {
		return Cart{}, fmt.Errorf("set %d of %q: %w", quantity, p.ID, catalog.ErrInsufficientStock)
	}
	// p.ID, not productID: GetProduct trims, and the stored ID must match.
	if err := s.repo.SetItem(ctx, userID, Item{ProductID: p.ID, Quantity: quantity}); err != nil {
		return Cart{}, fmt.Errorf("set cart line: %w", err)
	}
	return s.View(ctx, userID)
}

// Remove takes the product out of the cart of userID and returns the new cart.
// A product that is not in the cart is not an error. It returns a wrapped
// Repository or catalog error.
func (s *Service) Remove(ctx context.Context, userID, productID string) (Cart, error) {
	if userID == "" {
		return Cart{}, errNoUser
	}
	if err := s.repo.RemoveItem(ctx, userID, strings.TrimSpace(productID)); err != nil {
		return Cart{}, fmt.Errorf("remove cart line: %w", err)
	}
	return s.View(ctx, userID)
}
