package catalog

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Service holds the catalog use cases. REST handlers and MCP tools call
// these methods; neither talks to the Repository directly.
type Service struct {
	repo  Repository
	newID func() (string, error) // replaceable in tests
}

// NewService takes its dependency explicitly (constructor injection).
// No DI container needed: this is plain Go.
// repo is where products are stored. It returns a ready-to-use Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo, newID: newID}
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

// SearchProducts finds products whose name or description contains Query,
// one page at a time, ordered by ID.
//
// in carries the query, the in-stock filter, the cursor (After) and the page
// size (0 = DefaultPageSize). It returns the page (Items is never nil;
// NextAfter is "" on the last page), a *ValidationError for a query over MaxQueryLen
// characters or a limit outside 1..MaxPageSize, or the wrapped Repository error.
func (s *Service) SearchProducts(ctx context.Context, in SearchInput) (Page, error) {
	var problems []FieldError
	if utf8.RuneCountInString(in.Query) > MaxQueryLen { // characters, not bytes
		problems = append(problems, FieldError{Field: "query", Message: fmt.Sprintf("must be at most %d characters", MaxQueryLen)})
	}
	limit := in.Limit
	switch {
	case limit == 0:
		limit = DefaultPageSize
	case limit < 0 || limit > MaxPageSize:
		problems = append(problems, FieldError{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", MaxPageSize)})
	}
	if len(problems) > 0 {
		return Page{}, &ValidationError{Fields: problems}
	}

	// Ask for ONE extra row. If it comes back, another page exists, and we
	// know that without a second query or an expensive COUNT(*).
	// The in-stock filter runs inside the repository: filtering AFTER taking
	// a page could return a short or even empty page while more matches exist.
	rows, err := s.repo.Search(ctx, SearchParams{
		Query:       in.Query,
		InStockOnly: in.InStockOnly,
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

// CreateProduct validates and stores a new product.
// p is stored as given, including its ID. It returns a *ValidationError, the
// wrapped Repository error, or nil.
func (s *Service) CreateProduct(ctx context.Context, p Product) error {
	if err := p.Validate(); err != nil {
		return err // already a *ValidationError; no extra context needed
	}
	if err := s.repo.Save(ctx, p); err != nil {
		return fmt.Errorf("save product %q: %w", p.ID, err)
	}
	return nil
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
	if err := s.repo.Save(ctx, p); err != nil {
		return Product{}, fmt.Errorf("add product: %w", err)
	}
	return p, nil
}
