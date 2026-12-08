package auth_test

import (
	"testing"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/auth/authtest"
)

// TestMemoryRepositoryContract runs the shared suite against MemoryRepository.
func TestMemoryRepositoryContract(t *testing.T) {
	authtest.Run(t, func(*testing.T) auth.Repository { return auth.NewMemoryRepository() })
}
