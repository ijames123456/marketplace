package httpx

import "github.com/ijames123456/marketplace/api/internal/catalog"

// Product is what clients see. It is NOT catalog.Product: the domain type
// can change without breaking the API, and the unit is spelled out in the
// field name so humans and AI agents cannot mistake satang for baht.
// It lives here because the product and the cart routes both send it.
type Product struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSatang int64  `json:"price_satang"`
	Stock       int    `json:"stock"`
	InStock     bool   `json:"in_stock"`
}

// ToProduct converts the domain product p into its public JSON shape.
func ToProduct(p catalog.Product) Product {
	return Product{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		PriceSatang: int64(p.Price),
		Stock:       p.Stock,
		InStock:     p.InStock(),
	}
}
