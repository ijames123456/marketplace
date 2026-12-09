package auth

import (
	"context"
	"time"
)

// Repository stores users and sessions. Every implementation must pass
// authtest.Run.
type Repository interface {
	// CreateUser stores u, or returns ErrEmailTaken. The check and the insert
	// are one step, so two registrations cannot both win.
	CreateUser(ctx context.Context, u User) error
	// UserByEmail returns the user with exactly that email, or ErrNotFound.
	UserByEmail(ctx context.Context, email string) (User, error)
	// CreateSession stores s, or returns ErrNotFound when s.UserID is unknown.
	CreateSession(ctx context.Context, s Session) error
	// UserBySession returns the owner of the session, or ErrNotFound when
	// there is none or it expires at or before now. now is a parameter so
	// every implementation follows the same clock and tests can move it.
	UserBySession(ctx context.Context, tokenHash []byte, now time.Time) (User, error)
	// DeleteSession removes the session. A missing session is not an error:
	// logging out twice must work.
	DeleteSession(ctx context.Context, tokenHash []byte) error
	// CreateAgentToken stores t in one atomic step: it deletes the owner's
	// tokens that expire at or before now, then refuses with
	// ErrTooManyAgentTokens when the owner already holds limit tokens, so two
	// requests at the same moment cannot both pass the cap. It returns
	// ErrNotFound when t.UserID is unknown.
	CreateAgentToken(ctx context.Context, t AgentToken, limit int, now time.Time) error
	// AgentByTokenHash returns the token with that hash, or ErrNotFound when
	// there is none or it expires at or before now. A session hash is not an
	// agent token hash, and the reverse.
	AgentByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (AgentToken, error)
	// DeleteAgentToken removes token id only when it belongs to userID. A
	// missing token or another owner's token is not an error and changes
	// nothing.
	DeleteAgentToken(ctx context.Context, userID, id string) error
}
