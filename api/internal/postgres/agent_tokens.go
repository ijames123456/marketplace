package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// CreateAgentToken inserts t in one transaction that first deletes the owner's
// tokens expiring at or before now, then refuses when limit tokens remain. It
// returns auth.ErrNotFound for an unknown user, auth.ErrTooManyAgentTokens, a
// wrapped driver or context error, or nil.
func (r *AuthRepository) CreateAgentToken(ctx context.Context, t auth.AgentToken, limit int, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return wrapErr(ctx, "begin agent token", err)
	}
	// After a successful Commit, Rollback does nothing.
	defer func() { _ = tx.Rollback(ctx) }()
	if err := checkAgentRoom(ctx, tx, t.UserID, limit, now); err != nil {
		return err
	}
	if err := insertAgentToken(ctx, tx, t); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrapErr(ctx, "commit agent token", err)
	}
	return nil
}

// checkAgentRoom locks the owner's row until tx ends, deletes the owner's
// expired tokens, then returns auth.ErrNotFound for an unknown user,
// auth.ErrTooManyAgentTokens when limit tokens remain, a wrapped driver or
// context error, or nil.
func checkAgentRoom(ctx context.Context, tx pgx.Tx, userID string, limit int, now time.Time) error {
	var one int
	err := tx.QueryRow(ctx, lockAgentOwnerSQL, userID).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.ErrNotFound
	}
	if err != nil {
		return wrapErr(ctx, "lock agent token owner", err)
	}
	if _, err := tx.Exec(ctx, pruneAgentTokensSQL, userID, now); err != nil {
		return wrapErr(ctx, "delete expired agent tokens", err)
	}
	// A separate statement after the lock: under READ COMMITTED it sees what the
	// previous holder of the lock committed.
	var held int
	if err := tx.QueryRow(ctx, countAgentTokensSQL, userID).Scan(&held); err != nil {
		return wrapErr(ctx, "count agent tokens", err)
	}
	if held >= limit {
		return auth.ErrTooManyAgentTokens
	}
	return nil
}

// insertAgentToken stores t inside tx. It returns auth.ErrNotFound for an
// unknown user, a wrapped driver or context error, or nil.
func insertAgentToken(ctx context.Context, tx pgx.Tx, t auth.AgentToken) error {
	_, err := tx.Exec(ctx, createAgentTokenSQL, t.ID, t.TokenHash, t.UserID, t.Name, scopeNames(t.Scopes), t.ExpiresAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
		return auth.ErrNotFound
	}
	if err != nil {
		return wrapErr(ctx, "create agent token", err)
	}
	return nil
}

// AgentByTokenHash returns the token still valid at now, auth.ErrNotFound, or a
// wrapped driver or context error.
func (r *AuthRepository) AgentByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (auth.AgentToken, error) {
	t := auth.AgentToken{TokenHash: tokenHash}
	var scopes []string
	err := r.pool.QueryRow(ctx, agentByHashSQL, tokenHash, now).Scan(&t.ID, &t.UserID, &t.Name, &scopes, &t.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.AgentToken{}, auth.ErrNotFound
	}
	if err != nil {
		return auth.AgentToken{}, wrapErr(ctx, "read agent token", err)
	}
	for _, s := range scopes {
		t.Scopes = append(t.Scopes, auth.Scope(s))
	}
	return t, nil
}

// DeleteAgentToken removes token id when userID owns it. It returns a wrapped
// driver or context error, or nil.
func (r *AuthRepository) DeleteAgentToken(ctx context.Context, userID, id string) error {
	if _, err := r.pool.Exec(ctx, deleteAgentTokenSQL, id, userID); err != nil {
		return wrapErr(ctx, "delete agent token", err)
	}
	return nil
}

// scopeNames converts scopes to plain strings, which pgx maps to TEXT[].
func scopeNames(scopes []auth.Scope) []string {
	out := make([]string, len(scopes))
	for i, s := range scopes {
		out[i] = string(s)
	}
	return out
}
