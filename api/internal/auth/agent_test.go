package auth

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// registeredUserID returns the ID of testEmail on a fresh service and its
// repository.
func registeredUserID(t *testing.T) (*Service, *MemoryRepository, string) {
	t.Helper()
	s, repo := newTestService(t)
	u, err := s.Register(context.Background(), testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	return s, repo, u.ID
}

// TestIssueAgentToken checks the shape of a new token and that only its hash
// is stored.
func TestIssueAgentToken(t *testing.T) {
	s, repo, uid := registeredUserID(t)
	got, err := s.IssueAgentToken(context.Background(), uid, "  helper  ", []string{"cart:write", "cart:read", "cart:read"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Value, "mkt_at_") || len(got.Value) > maxAgentTokenLength {
		t.Errorf("token %q has the wrong shape", got.Value)
	}
	if !strings.HasPrefix(got.ID, "at_") || got.ID == got.Value {
		t.Errorf("id = %q", got.ID)
	}
	if got.Name != "helper" {
		t.Errorf("name = %q, want it trimmed", got.Name)
	}
	if want := []Scope{ScopeCartRead, ScopeCartWrite}; !slices.Equal(got.Scopes, want) {
		t.Errorf("scopes = %v, want %v sorted without duplicates", got.Scopes, want)
	}
	stored, ok := repo.agents[string(hashToken(got.Value))]
	if !ok || stored.ID != got.ID {
		t.Fatal("the repository does not hold the token under the SHA-256 of its value")
	}
	if len(repo.agents) != 1 || len(stored.TokenHash) != 32 {
		t.Errorf("stored %d tokens, hash length %d; want 1 and 32", len(repo.agents), len(stored.TokenHash))
	}
}

// TestIssueAgentTokenValidation covers every refusal; nothing may be stored.
func TestIssueAgentTokenValidation(t *testing.T) {
	tests := []struct {
		name   string
		in     string
		scopes []string
		field  string
	}{
		{"blank name", "   ", []string{"cart:read"}, "name"},
		{"name over 100 characters", strings.Repeat("ก", 101), []string{"cart:read"}, "name"},
		{"no scopes", "x", nil, "scopes"},
		{"unknown scope", "x", []string{"admin"}, "scopes"},
		{"a known scope does not excuse an unknown one", "x", []string{"cart:read", "cart:delete"}, "scopes"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, repo, uid := registeredUserID(t)
			_, err := s.IssueAgentToken(context.Background(), uid, tc.in, tc.scopes)
			var verr *ValidationError
			if !errors.As(err, &verr) || verr.Fields[0].Field != tc.field {
				t.Fatalf("err = %v, want a ValidationError on %q", err, tc.field)
			}
			if len(repo.agents) != 0 {
				t.Errorf("%d tokens stored after a refusal", len(repo.agents))
			}
		})
	}
}

// TestAuthenticateAgent covers a good token, junk that never reaches the
// repository, a session token (a different kind) and an unknown user.
func TestAuthenticateAgent(t *testing.T) {
	s, _, uid := registeredUserID(t)
	ctx := context.Background()
	issued, err := s.IssueAgentToken(ctx, uid, "helper", []string{"products:read"})
	if err != nil {
		t.Fatal(err)
	}
	agent, err := s.AuthenticateAgent(ctx, issued.Value)
	if err != nil || agent.UserID != uid || agent.TokenID != issued.ID || !agent.Has(ScopeProductsRead) || agent.Has(ScopeCartWrite) {
		t.Fatalf("agent = %+v, err = %v", agent, err)
	}

	_, session, err := s.Login(ctx, testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]string{
		"empty":            "",
		"no prefix":        strings.TrimPrefix(issued.Value, agentTokenPrefix),
		"a session token":  session.Value,
		"unknown":          agentTokenPrefix + strings.Repeat("A", 43),
		"over the maximum": agentTokenPrefix + strings.Repeat("A", 100),
	} {
		if _, err := s.AuthenticateAgent(ctx, token); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%s: err = %v, want ErrUnauthenticated", name, err)
		}
	}
	// And the reverse: an agent token is not a session.
	if _, err := s.Authenticate(ctx, issued.Value); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("an agent token worked as a session: %v", err)
	}
}

// TestAgentTokenExpires moves the clock to the exact expiry.
func TestAgentTokenExpires(t *testing.T) {
	s, _, uid := registeredUserID(t)
	start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return start }
	issued, err := s.IssueAgentToken(context.Background(), uid, "helper", []string{"cart:read"})
	if err != nil {
		t.Fatal(err)
	}
	if want := start.Add(AgentTokenTTL); !issued.ExpiresAt.Equal(want) {
		t.Errorf("expires %v, want %v", issued.ExpiresAt, want)
	}
	s.now = func() time.Time { return start.Add(AgentTokenTTL - time.Second) }
	if _, err := s.AuthenticateAgent(context.Background(), issued.Value); err != nil {
		t.Errorf("one second before expiry: %v", err)
	}
	s.now = func() time.Time { return start.Add(AgentTokenTTL) }
	if _, err := s.AuthenticateAgent(context.Background(), issued.Value); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("at expiry: %v, want ErrUnauthenticated", err)
	}
}

// TestRevokeAgentToken checks that revoking works at once, only for the owner,
// and that a second revoke is not an error.
func TestRevokeAgentToken(t *testing.T) {
	s, _, uid := registeredUserID(t)
	ctx := context.Background()
	issued, err := s.IssueAgentToken(ctx, uid, "helper", []string{"cart:read"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeAgentToken(ctx, "u_someone_else", issued.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AuthenticateAgent(ctx, issued.Value); err != nil {
		t.Fatalf("another user's revoke ended the token: %v", err)
	}
	for range 2 {
		if err := s.RevokeAgentToken(ctx, uid, issued.ID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.AuthenticateAgent(ctx, issued.Value); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("after revoke: %v, want ErrUnauthenticated", err)
	}
}
