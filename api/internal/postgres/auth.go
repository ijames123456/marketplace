package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

const (
	createUserSQL    = `INSERT INTO users (id, email, password_hash) VALUES ($1, $2, $3)`
	userByEmailSQL   = `SELECT id, email, password_hash FROM users WHERE email = $1`
	createSessionSQL = `INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`
	userBySessionSQL = `SELECT u.id, u.email, u.password_hash
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > $2`
	deleteSessionSQL = `DELETE FROM sessions WHERE token_hash = $1`

	createAgentTokenSQL = `INSERT INTO agent_tokens (id, token_hash, user_id, name, scopes, expires_at) VALUES ($1, $2, $3, $4, $5, $6)`
	agentByHashSQL      = `SELECT id, user_id, name, scopes, expires_at FROM agent_tokens WHERE token_hash = $1 AND expires_at > $2`
	// Locking the owner's row serialises two issues by the same user, so both
	// cannot read the count before either has inserted. Zero rows: no such user.
	lockAgentOwnerSQL   = `SELECT 1 FROM users WHERE id = $1 FOR UPDATE`
	pruneAgentTokensSQL = `DELETE FROM agent_tokens WHERE user_id = $1 AND expires_at <= $2`
	countAgentTokensSQL = `SELECT count(*) FROM agent_tokens WHERE user_id = $1`
	// The owner is part of the WHERE, so one user cannot revoke another's token.
	deleteAgentTokenSQL = `DELETE FROM agent_tokens WHERE id = $1 AND user_id = $2`
)

// PostgreSQL error codes (SQLSTATE) that have a meaning in the domain.
const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

// AuthRepository stores users and sessions in PostgreSQL.
type AuthRepository struct {
	pool *pgxpool.Pool
}

// Compile-time check that the interface is satisfied.
var _ auth.Repository = (*AuthRepository)(nil)

// NewAuthRepository returns a repository that uses pool. The caller owns and
// closes the pool.
func NewAuthRepository(pool *pgxpool.Pool) *AuthRepository {
	return &AuthRepository{pool: pool}
}

// CreateUser inserts u. It returns auth.ErrEmailTaken, a wrapped driver or
// context error, or nil.
func (r *AuthRepository) CreateUser(ctx context.Context, u auth.User) error {
	_, err := r.pool.Exec(ctx, createUserSQL, u.ID, u.Email, u.PasswordHash)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "users_email_unique" {
		return auth.ErrEmailTaken
	}
	if err != nil {
		return wrapErr(ctx, "create user", err)
	}
	return nil
}

// UserByEmail returns the user with that email, auth.ErrNotFound, or a
// wrapped driver or context error.
func (r *AuthRepository) UserByEmail(ctx context.Context, email string) (auth.User, error) {
	return scanUser(ctx, r.pool.QueryRow(ctx, userByEmailSQL, email))
}

// CreateSession inserts s. It returns auth.ErrNotFound for an unknown user, a
// wrapped driver or context error, or nil.
func (r *AuthRepository) CreateSession(ctx context.Context, s auth.Session) error {
	_, err := r.pool.Exec(ctx, createSessionSQL, s.TokenHash, s.UserID, s.ExpiresAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return auth.ErrNotFound
	}
	if err != nil {
		return wrapErr(ctx, "create session", err)
	}
	return nil
}

// UserBySession returns the owner of a session still valid at now,
// auth.ErrNotFound, or a wrapped driver or context error.
func (r *AuthRepository) UserBySession(ctx context.Context, tokenHash []byte, now time.Time) (auth.User, error) {
	return scanUser(ctx, r.pool.QueryRow(ctx, userBySessionSQL, tokenHash, now))
}

// DeleteSession removes the session if it exists. It returns a wrapped driver
// or context error, or nil.
func (r *AuthRepository) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if _, err := r.pool.Exec(ctx, deleteSessionSQL, tokenHash); err != nil {
		return wrapErr(ctx, "delete session", err)
	}
	return nil
}

// scanUser reads one user from row. It returns auth.ErrNotFound when there is
// no row, or a wrapped driver or context error.
func scanUser(ctx context.Context, row pgx.Row) (auth.User, error) {
	var u auth.User
	err := row.Scan(&u.ID, &u.Email, &u.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.User{}, wrapErr(ctx, "read user", err)
	}
	return u, nil
}
