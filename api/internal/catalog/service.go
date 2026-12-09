package catalog

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Service holds the catalog use cases. REST handlers and MCP tools call
// these methods; neither talks to the Repository directly.
type Service struct {
	repo  Repository
	newID func() (string, error) // replaceable in tests
	now   func() time.Time       // replaceable in tests
}

// NewService takes its dependency explicitly (constructor injection).
// No DI container needed: this is plain Go.
// repo is where products are stored. It returns a ready-to-use Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, newID: newID, now: time.Now}
}

// GetProduct returns one product. Errors are wrapped with %w so callers
// can still detect ErrNotFound with errors.Is.
//
// id is trimmed first. It returns the product, a *ValidationError for an
// empty id, or the wrapped Repository error.
func (s *Service) GetProduct(ctx context.Context, id string) (Product, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Product{}, &ValidationError{Fields: []FieldError{{Field: "id", Message: "must not be empty"}}}
	}
	p, err := s.repo.Get(ctx, id)
	if err != nil {
		return Product{}, fmt.Errorf("get product %q: %w", id, err)
	}
	return p, nil
}

// Page sizes. The default protects callers who send no limit; the maximum
// protects the database from callers who send a huge one.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// SearchInput is a search request as the Service sees it.
type SearchInput struct {
	Query       string
	InStockOnly bool
	MinPrice    Money  // inclusive; 0 = no lower bound
	MaxPrice    Money  // inclusive; 0 = no upper bound
	After       string // ID of the last product of the previous page; "" = first page
	Limit       int    // 0 = DefaultPageSize
}

// Page is one page of results.
type Page struct {
	Items []Product
	// NextAfter is the value to pass as After to get the next page.
	// "" means this was the last page.
	NextAfter string
}

// validateSearch checks the values of in. It returns one FieldError per broken
// rule, or nil when the search is acceptable. Limit 0 means the default.
func validateSearch(in SearchInput) []FieldError {
	var problems []FieldError
	if utf8.RuneCountInString(in.Query) > MaxQueryLen { // characters, not bytes
		problems = append(problems, FieldError{Field: "query", Message: fmt.Sprintf("must be at most %d characters", MaxQueryLen)})
	}
	if in.Limit < 0 || in.Limit > MaxPageSize {
		problems = append(problems, FieldError{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", MaxPageSize)})
	}
	return append(problems, validatePriceRange(in.MinPrice, in.MaxPrice)...)
}

// validatePriceRange checks the bounds low and high, where 0 means no bound.
// It returns one FieldError per broken rule, or nil.
func validatePriceRange(low, high Money) []FieldError {
	var problems []FieldError
	outOfRange := fmt.Sprintf("must be between 1 and %d", MaxPrice)
	if low < 0 || low > MaxPrice {
		problems = append(problems, FieldError{Field: "min_price", Message: outOfRange})
	}
	if high < 0 || high > MaxPrice {
		problems = append(problems, FieldError{Field: "max_price", Message: outOfRange})
	}
	// An empty range is a mistake of the caller, not "no results".
	if high > 0 && low > high {
		problems = append(problems, FieldError{Field: "min_price", Message: "must not be above the maximum price"})
	}
	return problems
}

// SearchProducts finds products whose name or description contains Query,
// one page at a time, ordered by ID.
//
// in carries the query, the in-stock and price filters, the cursor (After) and the page
// size (0 = DefaultPageSize). It returns the page (Items is never nil;
// NextAfter is "" on the last page), a *ValidationError for a query over MaxQueryLen
// characters, a limit outside 1..MaxPageSize or a bad price range, or the wrapped Repository error.
func (s *Service) SearchProducts(ctx context.Context, in SearchInput) (Page, error) {
	if problems := validateSearch(in); len(problems) > 0 {
		return Page{}, &ValidationError{Fields: problems}
	}
	limit := in.Limit
	if limit == 0 {
		limit = DefaultPageSize
	}

	// Ask for ONE extra row. If it comes back, another page exists, and we
	// know that without a second query or an expensive COUNT(*).
	// The in-stock filter runs inside the repository: filtering AFTER taking
	// a page could return a short or even empty page while more matches exist.
	rows, err := s.repo.Search(ctx, SearchParams{
		Query:       in.Query,
		InStockOnly: in.InStockOnly,
		MinPrice:    in.MinPrice,
		MaxPrice:    in.MaxPrice,
		AfterID:     in.After,
		Limit:       limit + 1,
	})
	if err != nil {
		return Page{}, fmt.Errorf("search products: %w", err)
	}

	page := Page{Items: rows}
	if len(rows) > limit {
		page.Items = rows[:limit]
		page.NextAfter = page.Items[limit-1].ID
	}
	return page, nil
}

// NewProduct is the input for AddProduct. It has no ID: the server assigns it.
type NewProduct struct {
	Name        string
	Description string
	Price       Money
	Stock       int
}

// AddProduct validates the input, assigns a fresh ID and stores the product.
// It returns the stored product so callers learn the ID.
//
// in is trimmed before validation. Errors are a *ValidationError, a failure to
// generate the ID, or the wrapped Repository error; nothing is stored then.
func (s *Service) AddProduct(ctx context.Context, in NewProduct) (Product, error) {
	p, err := s.prepare(in)
	if err != nil {
		return Product{}, err
	}
	if err := s.repo.Save(ctx, p); err != nil {
		return Product{}, fmt.Errorf("add product: %w", err)
	}
	return p, nil
}

// prepare trims and validates in and gives it a fresh ID. It returns the
// product ready to store, a *ValidationError, or the ID generator's error.
func (s *Service) prepare(in NewProduct) (Product, error) {
	p := Product{
		Name:        strings.TrimSpace(in.Name),
		Description: strings.TrimSpace(in.Description),
		Price:       in.Price,
		Stock:       in.Stock,
	}
	if err := p.Validate(); err != nil {
		return Product{}, err
	}
	id, err := s.newID()
	if err != nil {
		return Product{}, err
	}
	p.ID = id
	return p, nil
}
