package cart

import (
	"context"
	"slices"
	"sync"
)

// MemoryRepository keeps carts in a map of slices: the slice order is the order
// the lines were added. It is safe for concurrent use.
type MemoryRepository struct {
	mu    sync.RWMutex
	carts map[string][]Item
}

// Compile-time check that the interface is satisfied.
var _ Repository = (*MemoryRepository)(nil)

// NewMemoryRepository takes no arguments and returns an empty repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{carts: map[string][]Item{}}
}

// Items returns a copy of the user's lines (never nil), or ctx's error. A copy,
// because the caller must not be able to change what is stored.
func (r *MemoryRepository) Items(ctx context.Context, userID string) ([]Item, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]Item{}, r.carts[userID]...), nil
}

// SetItem adds or replaces one line. It returns ErrCartFull for a new line in a
// full cart, ctx's error, or nil.
func (r *MemoryRepository) SetItem(ctx context.Context, userID string, item Item) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// One write lock around search and write: two first adds of the same
	// product cannot both decide that the line is missing.
	r.mu.Lock()
	defer r.mu.Unlock()
	i := indexOf(r.carts[userID], item.ProductID)
	// Counted under the same lock as the append, so no other call can add a line
	// between the two.
	if i < 0 && len(r.carts[userID]) >= MaxLines {
		return ErrCartFull
	}
	if i < 0 {
		r.carts[userID] = append(r.carts[userID], item)
		return nil
	}
	r.carts[userID][i] = item
	return nil
}

// RemoveItem deletes one line if it is there. It returns ctx's error or nil.
func (r *MemoryRepository) RemoveItem(ctx context.Context, userID, productID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if i := indexOf(r.carts[userID], productID); i >= 0 {
		r.carts[userID] = slices.Delete(r.carts[userID], i, i+1)
	}
	return nil
}

// indexOf returns the position of productID in items, or -1.
func indexOf(items []Item, productID string) int {
	return slices.IndexFunc(items, func(it Item) bool { return it.ProductID == productID })
}
