package catalog

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// MemoryRepository stores products in a map. It is safe for concurrent use
// because an HTTP server handles each request in its own goroutine.
type MemoryRepository struct {
	mu       sync.RWMutex
	products map[string]Product
}

// Compile-time check: the build fails if MemoryRepository stops satisfying Repository.
var _ Repository = (*MemoryRepository)(nil)

// NewMemoryRepository returns a repository pre-filled with the given products.
func NewMemoryRepository(seed ...Product) *MemoryRepository {
	r := &MemoryRepository{products: make(map[string]Product, len(seed))}
	for _, p := range seed {
		r.products[p.ID] = p
	}
	return r
}

func (r *MemoryRepository) Get(ctx context.Context, id string) (Product, error) {
	if err := ctx.Err(); err != nil { // context is cooperative: we must look at it ourselves
		return Product{}, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.products[id]
	if !ok {
		return Product{}, ErrNotFound
	}
	return p, nil
}

func (r *MemoryRepository) Search(ctx context.Context, params SearchParams) ([]Product, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if params.Limit < 1 {
		return nil, fmt.Errorf("search products: limit must be at least 1, got %d", params.Limit)
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	q := strings.ToLower(strings.TrimSpace(params.Query))
	result := []Product{} // empty slice, not nil: encodes as [] in JSON later
	for _, p := range r.products {
		if p.ID <= params.AfterID { // string order = the same order we sort by below
			continue
		}
		if params.InStockOnly && !p.InStock() {
			continue
		}
		if q == "" ||
			strings.Contains(strings.ToLower(p.Name), q) ||
			strings.Contains(strings.ToLower(p.Description), q) {
			result = append(result, p)
		}
	}
	// Map iteration order is random in Go; sort for stable output and tests.
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	if len(result) > params.Limit {
		result = result[:params.Limit]
	}
	return result, nil
}

func (r *MemoryRepository) Save(ctx context.Context, p Product) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.products[p.ID] = p
	return nil
}

func (r *MemoryRepository) ReserveStock(ctx context.Context, id string, qty int) (Product, error) {
	if err := ctx.Err(); err != nil {
		return Product{}, err
	}
	if qty < 1 { // a negative qty would ADD stock
		return Product{}, fmt.Errorf("reserve stock: qty must be at least 1, got %d", qty)
	}
	// One write lock around read, check and write: no other goroutine can slip
	// in between. Locking Get and Save separately would not be enough.
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.products[id]
	if !ok {
		return Product{}, ErrNotFound
	}
	if p.Stock < qty {
		return Product{}, ErrInsufficientStock
	}
	p.Stock -= qty
	r.products[id] = p
	return p, nil
}

func (r *MemoryRepository) ReserveMany(ctx context.Context, items []Reservation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	// A map has no rollback, so build the changes on the side and write them
	// back only after every item has passed.
	changed := map[string]Product{}
	for _, it := range items {
		if it.Qty < 1 {
			return fmt.Errorf("reserve many: qty must be at least 1, got %d", it.Qty)
		}
		p, ok := changed[it.ID] // the same product may appear twice
		if !ok {
			if p, ok = r.products[it.ID]; !ok {
				return ErrNotFound
			}
		}
		if p.Stock < it.Qty {
			return ErrInsufficientStock
		}
		p.Stock -= it.Qty
		changed[it.ID] = p
	}
	for id, p := range changed {
		r.products[id] = p
	}
	return nil
}
