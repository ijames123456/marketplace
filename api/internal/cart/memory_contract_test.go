package cart_test

import (
	"testing"

	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/cart/carttest"
)

// TestMemoryRepositoryContract runs the shared suite against the memory store.
func TestMemoryRepositoryContract(t *testing.T) {
	carttest.Run(t, func(*testing.T) cart.Repository { return cart.NewMemoryRepository() })
}
