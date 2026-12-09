package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// AgentTokenTTL is the fixed lifetime of an agent token. The client does
	// not choose it: one less input to validate, and no token lives for ever.
	AgentTokenTTL = 30 * 24 * time.Hour

	// MaxAgentTokens is how many live tokens one user may hold. Without a cap a
	// loop over POST /agent-tokens would grow the table without bound.
	MaxAgentTokens = 20

	// agentTokenPrefix lets a secret scanner (gitleaks, GitHub) recognise a
	// leaked token, and lets a human tell it from a session token at a glance.
	agentTokenPrefix = "mkt_at_"
	// maxAgentTokenLength rejects junk before hashing; a real token is 50 long.
	maxAgentTokenLength = 64
	maxAgentNameLength  = 100
)

// Scope is one thing an agent token may do. The set is closed: a scope that is
// not listed here cannot be issued, so a typo never becomes a silent grant.
type Scope string

// The scopes. Every MCP tool names the one it needs and checks it in code.
const (
	ScopeProductsRead Scope = "products:read"
	ScopeCartRead     Scope = "cart:read"
	ScopeCartWrite    Scope = "cart:write"
)

// knownScopes is only used for membership checks.
var knownScopes = map[Scope]bool{ScopeProductsRead: true, ScopeCartRead: true, ScopeCartWrite: true}

// AgentToken is a stored agent token. Like a session it keeps only the SHA-256
// of the token, never the token. ID names the token for revocation and logs.
type AgentToken struct {
	ID        string
	TokenHash []byte
	UserID    string
	Name      string
	Scopes    []Scope // sorted, no duplicates, at least one
	ExpiresAt time.Time
}

// Agent is who a valid agent token speaks for: the owner and the scopes the
// owner granted. Nothing in it is chosen by the agent.
type Agent struct {
	UserID  string
	TokenID string
	Scopes  []Scope
}

// Has takes a scope s and reports whether the agent holds it.
func (a Agent) Has(s Scope) bool { return slices.Contains(a.Scopes, s) }

// IssuedAgentToken is what the owner gets once, when a token is created. Value
// is the only copy of the token: the server keeps its hash.
type IssuedAgentToken struct {
	ID        string
	Value     string
	Name      string
	Scopes    []Scope
	ExpiresAt time.Time
}

// parseScopes checks raw scope names. It returns them sorted without
// duplicates, or a *FieldError when there are none or one is unknown.
func parseScopes(raw []string) ([]Scope, *FieldError) {
	if len(raw) == 0 {
		return nil, &FieldError{"scopes", "must list at least one scope"}
	}
	out := make([]Scope, 0, len(raw))
	for _, r := range raw {
		s := Scope(r)
		if !knownScopes[s] {
			return nil, &FieldError{"scopes", fmt.Sprintf("unknown scope %q: use products:read, cart:read or cart:write", r)}
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// validateAgentRequest checks a trimmed name and raw scopes. It returns the
// clean scopes, or a *ValidationError listing every problem.
func validateAgentRequest(name string, rawScopes []string) ([]Scope, error) {
	var fields []FieldError
	// Characters, not bytes: one Thai letter is three bytes.
	if n := utf8.RuneCountInString(name); name == "" || n > maxAgentNameLength {
		fields = append(fields, FieldError{"name", fmt.Sprintf("must not be blank and at most %d characters", maxAgentNameLength)})
	}
	scopes, fe := parseScopes(rawScopes)
	if fe != nil {
		fields = append(fields, *fe)
	}
	if fields != nil {
		return nil, &ValidationError{Fields: fields}
	}
	return scopes, nil
}

// IssueAgentToken creates a token for userID. name says what it is for;
// rawScopes are the scope names to grant. It returns the token with its
// one-time value, a *ValidationError, ErrTooManyAgentTokens when the user
// already holds MaxAgentTokens live tokens, or a storage error.
//
// userID must come from a logged-in session, never from the request body: only
// a person can issue a token, so an agent cannot widen its own scopes.
func (s *Service) IssueAgentToken(ctx context.Context, userID, name string, rawScopes []string) (IssuedAgentToken, error) {
	name = strings.TrimSpace(name)
	scopes, err := validateAgentRequest(name, rawScopes)
	if err != nil {
		return IssuedAgentToken{}, err
	}
	id, err := newAgentTokenID()
	if err != nil {
		return IssuedAgentToken{}, err
	}
	raw, err := newToken()
	if err != nil {
		return IssuedAgentToken{}, err
	}
	value := agentTokenPrefix + raw
	t := AgentToken{ID: id, TokenHash: hashToken(value), UserID: userID, Name: name, Scopes: scopes, ExpiresAt: s.now().Add(AgentTokenTTL)}
	if err := s.repo.CreateAgentToken(ctx, t, MaxAgentTokens, s.now()); err != nil {
		return IssuedAgentToken{}, fmt.Errorf("create agent token: %w", err)
	}
	return IssuedAgentToken{ID: id, Value: value, Name: name, Scopes: scopes, ExpiresAt: t.ExpiresAt}, nil
}

// AuthenticateAgent returns the Agent that token speaks for, ErrUnauthenticated
// when the token is empty, malformed, unknown or expired, or a storage error.
// Revocation is immediate because every call reads the repository.
func (s *Service) AuthenticateAgent(ctx context.Context, token string) (Agent, error) {
	if !strings.HasPrefix(token, agentTokenPrefix) || len(token) > maxAgentTokenLength {
		return Agent{}, ErrUnauthenticated
	}
	t, err := s.repo.AgentByTokenHash(ctx, hashToken(token), s.now())
	if errors.Is(err, ErrNotFound) {
		return Agent{}, ErrUnauthenticated
	}
	if err != nil {
		return Agent{}, fmt.Errorf("find agent token: %w", err)
	}
	return Agent{UserID: t.UserID, TokenID: t.ID, Scopes: t.Scopes}, nil
}

// RevokeAgentToken deletes token id if it belongs to userID. Another owner's
// token, an unknown id and a second revoke all return nil: the caller learns
// nothing about tokens that are not theirs. It returns a storage error or nil.
func (s *Service) RevokeAgentToken(ctx context.Context, userID, id string) error {
	if err := s.repo.DeleteAgentToken(ctx, userID, id); err != nil {
		return fmt.Errorf("delete agent token: %w", err)
	}
	return nil
}

// newAgentTokenID takes no arguments and returns "at_" plus 128 random bits,
// or an error when no randomness is available.
func newAgentTokenID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read agent token id: %w", err)
	}
	return "at_" + hex.EncodeToString(b), nil
}
