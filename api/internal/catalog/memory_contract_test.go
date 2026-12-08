package catalog_test

import (
	"testing"

	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/catalog/repotest"
)

// TestMemoryRepositoryContract runs the repotest suite against a fresh, empty
// MemoryRepository per subtest. t is the test; it returns nothing.
//
// The external test package (catalog_test) is required here: repotest imports
// catalog, so a test inside package catalog importing repotest would be an
// import cycle.
func TestMemoryRepositoryContract(t *testing.T) {
	repotest.Run(t, func(t *testing.T) catalog.Repository {
		return catalog.NewMemoryRepository()
	})
}
