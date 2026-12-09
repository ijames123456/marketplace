package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// CreateAgentToken inserts t. It returns auth.ErrNotFound for an unknown user,
// a wrapped driver or context error, or nil.
func (r *AuthRepository) CreateAgentToken(ctx context.Context, t auth.AgentToken) error {
	_, err := r.pool.Exec(ctx, createAgentTokenSQL, t.ID, t.TokenHash, t.UserID, t.Name, scopeNames(t.Scopes), t.ExpiresAt)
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
