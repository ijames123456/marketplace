package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/auth/authtest"
)

// newTestAuthRepo returns a repository over EMPTY users and sessions tables.
func newTestAuthRepo(t *testing.T) *AuthRepository {
	t.Helper()
	pool := newTestPool(t)
	truncate(t, pool, "TRUNCATE idempotency_keys, cart_items, agent_tokens, sessions, users")
	return NewAuthRepository(pool)
}

// TestAuthRepositoryContract runs the shared suite against PostgreSQL.
func TestAuthRepositoryContract(t *testing.T) {
	testDSN(t) // skip the whole test early
	authtest.Run(t, func(t *testing.T) auth.Repository { return newTestAuthRepo(t) })
}

// TestDatabaseRejectsUnhashedPassword proves the CHECK constraint is there.
func TestDatabaseRejectsUnhashedPassword(t *testing.T) {
	repo := newTestAuthRepo(t)
	u := auth.User{ID: "u_x", Email: "x@example.com", PasswordHash: "plain text"}
	err := repo.CreateUser(context.Background(), u)
	// Any other failure would also be an error, so name the constraint.
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "users_password_argon2id" {
		t.Fatalf("CreateUser = %v, want a violation of users_password_argon2id", err)
	}
}
