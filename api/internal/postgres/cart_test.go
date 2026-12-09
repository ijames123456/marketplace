package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/cart/carttest"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// newTestCartRepo returns a repository with empty carts, in which the users and
// products of carttest exist.
func newTestCartRepo(t *testing.T) *CartRepository {
	t.Helper()
	pool := newTestPool(t)
	truncate(t, pool, "TRUNCATE idempotency_keys, cart_items, agent_tokens, sessions, users, products")
	ctx := context.Background()
	users := NewAuthRepository(pool)
	for _, id := range []string{carttest.Alice, carttest.Bob} {
		u := auth.User{ID: id, Email: id + "@example.com", PasswordHash: "$argon2id$fixture"}
		if err := users.CreateUser(ctx, u); err != nil {
			t.Fatalf("create user: %v", err)
		}
	}
	products := NewProductRepository(pool)
	for _, id := range carttest.ProductIDs() {
		if err := products.Save(ctx, catalog.Product{ID: id, Name: id, Price: 1, Stock: 99}); err != nil {
			t.Fatalf("save product: %v", err)
		}
	}
	return NewCartRepository(pool)
}

// TestCartRepositoryContract runs the shared suite against PostgreSQL.
func TestCartRepositoryContract(t *testing.T) {
	testDSN(t) // skip the whole test early
	carttest.Run(t, func(t *testing.T) cart.Repository { return newTestCartRepo(t) })
}

// TestCartUnknownProduct checks that the foreign key becomes the domain error.
func TestCartUnknownProduct(t *testing.T) {
	repo := newTestCartRepo(t)
	err := repo.SetItem(context.Background(), carttest.Alice, cart.Item{ProductID: "nope", Quantity: 1})
	if !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("SetItem = %v, want ErrNotFound", err)
	}
}

// TestDatabaseRejectsZeroQuantity proves the CHECK constraint is there.
func TestDatabaseRejectsZeroQuantity(t *testing.T) {
	repo := newTestCartRepo(t)
	err := repo.SetItem(context.Background(), carttest.Alice, cart.Item{ProductID: "p01", Quantity: 0})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "cart_items_quantity_range" {
		t.Fatalf("SetItem = %v, want a violation of cart_items_quantity_range", err)
	}
}
