package catalog

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryRepository stores products in a map. It is safe for concurrent use
// because an HTTP server handles each request in its own goroutine.
type MemoryRepository struct {
	mu       sync.RWMutex
	products map[string]Product
	keys     map[keyScope]keyRecord
}

// keyScope is what makes an idempotency key unique.
type keyScope struct{ owner, key string }

// keyRecord is what a key remembers. product is a copy, so later stock changes
// do not alter a replayed answer.
type keyRecord struct {
	fingerprint []byte
	product     Product
	expiresAt   time.Time
}

// Compile-time check: the build fails if MemoryRepository stops satisfying Repository.
var _ Repository = (*MemoryRepository)(nil)

// NewMemoryRepository returns a repository pre-filled with the given products.
// seed may be empty; a later product with the same ID replaces an earlier one.
func NewMemoryRepository(seed ...Product) *MemoryRepository {
	r := &MemoryRepository{products: make(map[string]Product, len(seed)), keys: map[keyScope]keyRecord{}}
	for _, p := range seed {
		r.products[p.ID] = p
	}
	return r
}

// Get returns the product with the given id, ErrNotFound when there is none,
// or ctx's error when ctx has already finished.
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

// Search returns the products selected by params, ordered by ID and at most
// params.Limit of them. The slice is never nil. It returns an error when
// params.Limit is below 1 or ctx has already finished.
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
		result = appendIfMatch(result, p, params, q)
	}
	// Map iteration order is random in Go; sort for stable output and tests.
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	if len(result) > params.Limit {
		result = result[:params.Limit]
	}
	return result, nil
}

// appendIfMatch returns result with p appended when p passes every filter of
// params, and result unchanged otherwise. q is params.Query already trimmed
// and lower-cased, so the work is not repeated for every product.
func appendIfMatch(result []Product, p Product, params SearchParams, q string) []Product {
	if p.ID <= params.AfterID { // string order = the same order we sort by below
		return result
	}
	if params.InStockOnly && !p.InStock() {
		return result
	}
	if !inPriceRange(p.Price, params) {
		return result
	}
	if q == "" ||
		strings.Contains(strings.ToLower(p.Name), q) ||
		strings.Contains(strings.ToLower(p.Description), q) {
		return append(result, p)
	}
	return result
}

// inPriceRange reports whether price is within the inclusive bounds of params.
// A bound of 0 does not restrict.
func inPriceRange(price Money, params SearchParams) bool {
	if price < params.MinPrice {
		return false
	}
	return params.MaxPrice == 0 || price <= params.MaxPrice
}

// Save stores p, replacing any product with the same ID (upsert). It returns
// ctx's error when ctx has already finished, otherwise nil.
func (r *MemoryRepository) Save(ctx context.Context, p Product) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.products[p.ID] = p
	return nil
}

// CreateOnce stores p and k together, or returns the product already saved with
// k. It returns ErrIdempotencyKeyReused or ctx's error, and then changes
// nothing.
func (r *MemoryRepository) CreateOnce(ctx context.Context, p Product, k IdempotencyKey) (Product, error) {
	if err := ctx.Err(); err != nil {
		return Product{}, err
	}
	// One write lock around the lookup and both writes: a second call with the
	// same key waits here and then finds the record.
	r.mu.Lock()
	defer r.mu.Unlock()
	scope := keyScope{k.Owner, k.Key}
	rec, ok := r.keys[scope]
	if !ok || !k.Now.Before(rec.expiresAt) {
		r.products[p.ID] = p
		r.keys[scope] = keyRecord{fingerprint: bytes.Clone(k.Fingerprint), product: p, expiresAt: k.ExpiresAt}
		return p, nil
	}
	if !bytes.Equal(rec.fingerprint, k.Fingerprint) {
		return Product{}, ErrIdempotencyKeyReused
	}
	return rec.product, nil
}

// ReserveStock subtracts qty from the stock of product id and returns the
// updated product. It returns an error for qty < 1, ErrNotFound,
// ErrInsufficientStock or ctx's error, and then changes nothing.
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

// ReserveMany reserves every item or none of them. It returns an error for a
// qty below 1, ErrNotFound, ErrInsufficientStock or ctx's error, and then no
// stock has changed; nil means every item was reserved.
func (r *MemoryRepository) ReserveMany(ctx context.Context, items []Reservation) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	// A map has no rollback, so build the changes on the side and write them
	// back only after every item has passed.
	changed := map[string]Product{}
	// The error check sits in the loop condition, so the first failing item
	// stops the loop without an if nested inside it.
	var err error
	for i := 0; err == nil && i < len(items); i++ {
		err = r.reserveInto(changed, items[i])
	}
	if err != nil {
		return err
	}
	for id, p := range changed {
		r.products[id] = p
	}
	return nil
}

// reserveInto subtracts it.Qty from the product in changed (or, the first time
// the product is seen, from a copy of the stored one) and records the result
// in changed. It never touches r.products. The caller must hold r.mu.
// It returns an error for a qty below 1, ErrNotFound or ErrInsufficientStock.
func (r *MemoryRepository) reserveInto(changed map[string]Product, it Reservation) error {
	if it.Qty < 1 {
		return fmt.Errorf("reserve many: qty must be at least 1, got %d", it.Qty)
	}
	p, ok := changed[it.ID] // the same product may appear twice
	if !ok {
		p, ok = r.products[it.ID]
	}
	if !ok {
		return ErrNotFound
	}
	if p.Stock < it.Qty {
		return ErrInsufficientStock
	}
	p.Stock -= it.Qty
	changed[it.ID] = p
	return nil
}
