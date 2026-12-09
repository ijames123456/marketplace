// Package authtest holds the behaviour every auth.Repository must have, so
// that the memory and PostgreSQL versions are interchangeable.
package authtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// Factory must return an EMPTY repository that no other test is using.
type Factory func(t *testing.T) auth.Repository

// fixtureHash only has the right prefix: PostgreSQL checks it (the memory
// repository does not), and no test here verifies a password.
const fixtureHash = "$argon2id$fixture"

// now is a whole second: PostgreSQL keeps microseconds, so nanoseconds would
// not survive the round trip and the "expires exactly now" case would lie.
var now = time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)

var alice = auth.User{ID: "u_alice", Email: "alice@example.com", PasswordHash: fixtureHash}

// hashOf returns a 32-byte stand-in for a token hash, filled with b.
func hashOf(b byte) []byte { return bytes.Repeat([]byte{b}, 32) }

// Run executes the whole suite on t, with a fresh repository from newRepo for
// each subtest.
func Run(t *testing.T, newRepo Factory) {
	tests := []struct {
		name string
		test func(*testing.T, auth.Repository)
	}{
		{"a created user can be found by email", testFindUser},
		{"a taken email is refused", testEmailTaken},
		{"concurrent registrations have one winner", testConcurrentRegistration},
		{"a session leads to its user", testSessions},
		{"expired sessions are not found", testExpiry},
		{"delete is idempotent", testDelete},
		{"a session needs a user", testSessionWithoutUser},
		{"a finished context is reported as such", testFinishedContext},
		{"an agent token leads to its owner and scopes", testAgentTokens},
		{"expired agent tokens are not found", testAgentExpiry},
		{"an agent token needs a user", testAgentTokenWithoutUser},
		{"the agent token cap is per owner and a revoke makes room", testAgentLimit},
		{"expired agent tokens do not count and are deleted", testAgentLimitIgnoresExpired},
		{"only the owner can delete an agent token", testAgentDelete},
		{"sessions and agent tokens are separate", testAgentSessionSeparate},
		{"a finished context is reported by agent methods", testAgentFinishedContext},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { tc.test(t, newRepo(t)) })
	}
}

// withAlice stores alice in repo, or stops t.
func withAlice(t *testing.T, repo auth.Repository) {
	t.Helper()
	if err := repo.CreateUser(context.Background(), alice); err != nil {
		t.Fatalf("create user: %v", err)
	}
}

// withSession stores a session of alice with the given hash and expiry.
func withSession(t *testing.T, repo auth.Repository, hash []byte, expires time.Time) {
	t.Helper()
	s := auth.Session{TokenHash: hash, UserID: alice.ID, ExpiresAt: expires}
	if err := repo.CreateSession(context.Background(), s); err != nil {
		t.Fatalf("create session: %v", err)
	}
}

// assertNoSession fails t unless repo does not know hash at the time now.
func assertNoSession(t *testing.T, repo auth.Repository, hash []byte) {
	t.Helper()
	if _, err := repo.UserBySession(context.Background(), hash, now); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("UserBySession = %v, want ErrNotFound", err)
	}
}

// testFindUser covers a hit and a miss of UserByEmail.
func testFindUser(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	got, err := repo.UserByEmail(context.Background(), alice.Email)
	if err != nil || got != alice {
		t.Errorf("UserByEmail = %+v, %v", got, err)
	}
	if _, err := repo.UserByEmail(context.Background(), "bob@example.com"); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("unknown email: %v, want ErrNotFound", err)
	}
}

// testEmailTaken registers the same email under another ID.
func testEmailTaken(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	other := auth.User{ID: "u_other", Email: alice.Email, PasswordHash: fixtureHash}
	if err := repo.CreateUser(context.Background(), other); !errors.Is(err, auth.ErrEmailTaken) {
		t.Errorf("err = %v, want ErrEmailTaken", err)
	}
}

// register waits for start, then tries to create user number i with alice's
// email and sends the outcome to results.
func register(repo auth.Repository, i int, start <-chan struct{}, results chan<- error) {
	<-start
	u := auth.User{ID: fmt.Sprintf("u_%d", i), Email: alice.Email, PasswordHash: fixtureHash}
	results <- repo.CreateUser(context.Background(), u)
}

// testConcurrentRegistration races 20 goroutines for one email.
func testConcurrentRegistration(t *testing.T, repo auth.Repository) {
	const attempts = 20
	start := make(chan struct{})
	results := make(chan error, attempts)
	for i := range attempts {
		go register(repo, i, start, results)
	}
	close(start)

	won := 0
	for range attempts {
		won += countWinner(t, <-results)
	}
	if won != 1 {
		t.Errorf("%d registrations succeeded, want 1", won)
	}
}

// countWinner returns 1 for a successful registration and 0 for a refused
// one. Any error other than ErrEmailTaken fails t.
func countWinner(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 1
	}
	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Errorf("unexpected error: %v", err)
	}
	return 0
}

// testSessions checks that a session leads back to its user.
func testSessions(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	withSession(t, repo, hashOf(1), now.Add(time.Hour))
	got, err := repo.UserBySession(context.Background(), hashOf(1), now)
	if err != nil || got != alice {
		t.Errorf("UserBySession = %+v, %v", got, err)
	}
	assertNoSession(t, repo, hashOf(2))
}

// testExpiry covers a past expiry and the exact boundary.
func testExpiry(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	withSession(t, repo, hashOf(1), now.Add(-time.Second))
	withSession(t, repo, hashOf(2), now)
	assertNoSession(t, repo, hashOf(1))
	assertNoSession(t, repo, hashOf(2))
}

// deleteOrFail removes hash from repo and fails t on an error.
func deleteOrFail(t *testing.T, repo auth.Repository, hash []byte) {
	t.Helper()
	if err := repo.DeleteSession(context.Background(), hash); err != nil {
		t.Errorf("DeleteSession: %v", err)
	}
}

// testDelete removes a session twice.
func testDelete(t *testing.T, repo auth.Repository) {
	withAlice(t, repo)
	withSession(t, repo, hashOf(1), now.Add(time.Hour))
	deleteOrFail(t, repo, hashOf(1))
	deleteOrFail(t, repo, hashOf(1))
	assertNoSession(t, repo, hashOf(1))
}

// testSessionWithoutUser expects ErrNotFound for an unknown owner.
func testSessionWithoutUser(t *testing.T, repo auth.Repository) {
	s := auth.Session{TokenHash: hashOf(1), UserID: "u_nobody", ExpiresAt: now.Add(time.Hour)}
	if err := repo.CreateSession(context.Background(), s); !errors.Is(err, auth.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

// assertCanceled fails t unless err is context.Canceled. name is the method.
func assertCanceled(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("%s: %v, want context.Canceled", name, err)
	}
}

// testFinishedContext calls every method with a cancelled context.
func testFinishedContext(t *testing.T, repo auth.Repository) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	session := auth.Session{TokenHash: hashOf(1), UserID: alice.ID, ExpiresAt: now}

	assertCanceled(t, "CreateUser", repo.CreateUser(ctx, alice))
	_, err := repo.UserByEmail(ctx, alice.Email)
	assertCanceled(t, "UserByEmail", err)
	assertCanceled(t, "CreateSession", repo.CreateSession(ctx, session))
	_, err = repo.UserBySession(ctx, hashOf(1), now)
	assertCanceled(t, "UserBySession", err)
	assertCanceled(t, "DeleteSession", repo.DeleteSession(ctx, hashOf(1)))
}
