// Package catalog holds the product catalog domain: types, rules and use cases.
// HTTP handlers (REST) and the MCP server will both call Service in this package,
// so Human and Agent share one set of business rules.
package catalog

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// Size limits. They keep one request from storing megabytes of text.
const (
	MaxNameLen        = 200  // characters, not bytes
	MaxDescriptionLen = 2000 // characters, not bytes
	MaxQueryLen       = 100  // characters, not bytes
)

// Money is an amount in satang (1 baht = 100 satang).
// Integers avoid floating-point rounding errors with prices.
type Money int64

// MaxPrice (1,000,000 baht) catches typos and keeps later totals far from int64 overflow.
const MaxPrice = Money(100_000_000)

// Product is a catalog item.
type Product struct {
	ID          string
	Name        string
	Description string
	Price       Money
	Stock       int
}

// InStock reports whether at least one unit is available.
// It has a value receiver because it only reads the product.
// It takes no arguments and returns true when Stock > 0.
func (p Product) InStock() bool {
	return p.Stock > 0
}

// Validate checks the business rules for a product.
// It takes no arguments (the receiver is the product to check).
// It returns a *ValidationError listing every broken rule, or nil.
func (p Product) Validate() error {
	var problems []FieldError
	if strings.TrimSpace(p.Name) == "" {
		problems = append(problems, FieldError{Field: "name", Message: "must not be empty"})
	}
	if utf8.RuneCountInString(p.Name) > MaxNameLen {
		problems = append(problems, FieldError{Field: "name", Message: fmt.Sprintf("must be at most %d characters", MaxNameLen)})
	}
	if utf8.RuneCountInString(p.Description) > MaxDescriptionLen {
		problems = append(problems, FieldError{Field: "description", Message: fmt.Sprintf("must be at most %d characters", MaxDescriptionLen)})
	}
	if p.Price <= 0 {
		problems = append(problems, FieldError{Field: "price", Message: "must be greater than 0"})
	}
	if p.Price > MaxPrice {
		problems = append(problems, FieldError{Field: "price", Message: fmt.Sprintf("must be at most %d satang", MaxPrice)})
	}
	if p.Stock < 0 {
		problems = append(problems, FieldError{Field: "stock", Message: "must not be negative"})
	}
	if len(problems) > 0 {
		return &ValidationError{Fields: problems}
	}
	return nil
}
