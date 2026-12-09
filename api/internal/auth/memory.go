package auth

import (
	"context"
	"sync"
	"time"
)

// MemoryRepository keeps users and sessions in maps. Everything is lost when
// the process exits.
type MemoryRepository struct {
	mu       sync.RWMutex
	users    map[string]User       // by ID
	idByMail map[string]string     // email -> ID
	sessions map[string]Session    // by string(TokenHash)
	agents   map[string]AgentToken // by string(TokenHash)
}

// Compile-time check that the interface is satisfied.
var _ Repository = (*MemoryRepository)(nil)

// NewMemoryRepository takes no arguments and returns an empty repository.
func NewMemoryRepository() *MemoryRepository {
	return &MemoryRepository{
		users:    map[string]User{},
		idByMail: map[string]string{},
		sessions: map[string]Session{},
		agents:   map[string]AgentToken{},
	}
}

// CreateUser stores u. It returns ErrEmailTaken, ctx's error, or nil.
func (r *MemoryRepository) CreateUser(ctx context.Context, u User) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, taken := r.idByMail[u.Email]; taken {
		return ErrEmailTaken
	}
	r.users[u.ID] = u
	r.idByMail[u.Email] = u.ID
	return nil
}

// UserByEmail returns the user with that email, ErrNotFound, or ctx's error.
func (r *MemoryRepository) UserByEmail(ctx context.Context, email string) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.idByMail[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return r.users[id], nil
}

// CreateSession stores s. It returns ErrNotFound for an unknown user, ctx's
// error, or nil.
func (r *MemoryRepository) CreateSession(ctx context.Context, s Session) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[s.UserID]; !ok {
		return ErrNotFound
	}
	r.sessions[string(s.TokenHash)] = s
	return nil
}

// UserBySession returns the owner of the session that is still valid at now,
// ErrNotFound, or ctx's error.
func (r *MemoryRepository) UserBySession(ctx context.Context, tokenHash []byte, now time.Time) (User, error) {
	if err := ctx.Err(); err != nil {
		return User{}, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.sessions[string(tokenHash)]
	if !ok || !s.ExpiresAt.After(now) {
		return User{}, ErrNotFound
	}
	return r.users[s.UserID], nil
}

// DeleteSession removes the session if it exists. It returns ctx's error or nil.
func (r *MemoryRepository) DeleteSession(ctx context.Context, tokenHash []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, string(tokenHash))
	return nil
}

// CreateAgentToken stores t after deleting the owner's tokens that expire at
// or before now. It returns ErrNotFound for an unknown user,
// ErrTooManyAgentTokens when the owner already holds limit tokens, ctx's error,
// or nil.
func (r *MemoryRepository) CreateAgentToken(ctx context.Context, t AgentToken, limit int, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[t.UserID]; !ok {
		return ErrNotFound
	}
	if r.pruneAndCount(t.UserID, now) >= limit {
		return ErrTooManyAgentTokens
	}
	r.agents[string(t.TokenHash)] = t
	return nil
}

// pruneAndCount deletes the tokens of userID that expire at or before now and
// returns how many of the owner's tokens are left. The caller holds r.mu.
func (r *MemoryRepository) pruneAndCount(userID string, now time.Time) int {
	live := 0
	for k, t := range r.agents {
		if t.UserID != userID {
			continue
		}
		if !t.ExpiresAt.After(now) {
			delete(r.agents, k)
			continue
		}
		live++
	}
	return live
}

// AgentByTokenHash returns the token that is still valid at now, ErrNotFound,
// or ctx's error.
func (r *MemoryRepository) AgentByTokenHash(ctx context.Context, tokenHash []byte, now time.Time) (AgentToken, error) {
	if err := ctx.Err(); err != nil {
		return AgentToken{}, err
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.agents[string(tokenHash)]
	if !ok || !t.ExpiresAt.After(now) {
		return AgentToken{}, ErrNotFound
	}
	return t, nil
}

// DeleteAgentToken removes token id when userID owns it. It returns ctx's
// error or nil.
func (r *MemoryRepository) DeleteAgentToken(ctx context.Context, userID, id string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, t := range r.agents {
		if t.ID == id && t.UserID == userID {
			delete(r.agents, k)
		}
	}
	return nil
}
