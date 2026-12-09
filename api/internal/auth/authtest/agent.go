package authtest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// agentToken returns a token of owner with the given id, hash and expiry.
func agentToken(id string, hash []byte, owner string, expires time.Time) auth.AgentToken {
	return auth.AgentToken{
		ID: id, TokenHash: hash, UserID: owner, Name: "shopping helper",
		Scopes: []auth.Scope{auth.ScopeCartRead, auth.ScopeProductsRead}, ExpiresAt: expires,
	}
}

// withAgentToken stores an agent token of alice, or stops t.
func withAgentToken(t *testing.T, repo auth.Repository, id string, hash []byte, expires time.Time) {
	t.Helper()
	if err := repo.CreateAgentToken(context.Background(), agentToken(id, hash, alice.ID, expires)); err != nil {
		t.Fatalf("create agent token: %v", err)
	}
}

// assertNoAgent fails t unless repo does not know hash at the time now.
func assertNoAgent(t *testing.T, repo auth.Repository, hash []byte) {
	t.Helper()
	if _, err := repo.AgentByTokenHash(context.Background(), hash, now); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("AgentByTokenHash = %v, want ErrNotFound", err)
	}
}

// testAgentTokens checks that a token comes back whole, scopes included.
func testAgentTokens(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	withAgentToken(t, repo, "at_1", hashOf(1), now.Add(time.Hour))
	got, err := repo.AgentByTokenHash(context.Background(), hashOf(1), now)
	if err != nil {
		t.Fatalf("AgentByTokenHash: %v", err)
	}
	want := agentToken("at_1", hashOf(1), alice.ID, now.Add(time.Hour))
	if got.ID != want.ID || got.UserID != want.UserID || got.Name != want.Name || !got.ExpiresAt.Equal(want.ExpiresAt) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if !slices.Equal(got.Scopes, want.Scopes) {
		t.Errorf("scopes = %v, want %v", got.Scopes, want.Scopes)
	}
	assertNoAgent(t, repo, hashOf(2))
}

// testAgentExpiry covers a past expiry and the exact boundary.
func testAgentExpiry(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	withAgentToken(t, repo, "at_1", hashOf(1), now.Add(-time.Second))
	withAgentToken(t, repo, "at_2", hashOf(2), now)
	assertNoAgent(t, repo, hashOf(1))
	assertNoAgent(t, repo, hashOf(2))
}

// testAgentTokenWithoutUser expects ErrNotFound for an unknown owner.
func testAgentTokenWithoutUser(t *testing.T, repo auth.Repository) {
	err := repo.CreateAgentToken(context.Background(), agentToken("at_1", hashOf(1), "u_nobody", now.Add(time.Hour)))
	if !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// testAgentDelete checks that another owner changes nothing and that deleting
// twice is fine.
func testAgentDelete(t *testing.T, repo auth.Repository) {
	ctx := context.Background()
	withAlice(t, repo)
	withAgentToken(t, repo, "at_1", hashOf(1), now.Add(time.Hour))

	if err := repo.DeleteAgentToken(ctx, "u_mallory", "at_1"); err != nil {
		t.Errorf("another owner: %v", err)
	}
	if _, err := repo.AgentByTokenHash(ctx, hashOf(1), now); err != nil {
		t.Errorf("token must survive another owner's delete: %v", err)
	}
	for range 2 {
		if err := repo.DeleteAgentToken(ctx, alice.ID, "at_1"); err != nil {
			t.Errorf("DeleteAgentToken: %v", err)
		}
	}
	assertNoAgent(t, repo, hashOf(1))
}

// testAgentSessionSeparate checks that a session hash is no agent token and
// the reverse, so a stolen session value cannot be used as an agent token.
func testAgentSessionSeparate(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	withSession(t, repo, hashOf(1), now.Add(time.Hour))
	withAgentToken(t, repo, "at_1", hashOf(2), now.Add(time.Hour))
	assertNoAgent(t, repo, hashOf(1))
	assertNoSession(t, repo, hashOf(2))
}

// testAgentFinishedContext calls every agent method with a cancelled context.
func testAgentFinishedContext(t *testing.T, repo auth.Repository) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	assertCanceled(t, "CreateAgentToken", repo.CreateAgentToken(ctx, agentToken("at_1", hashOf(1), alice.ID, now)))
	_, err := repo.AgentByTokenHash(ctx, hashOf(1), now)
	assertCanceled(t, "AgentByTokenHash", err)
	assertCanceled(t, "DeleteAgentToken", repo.DeleteAgentToken(ctx, alice.ID, "at_1"))
}
