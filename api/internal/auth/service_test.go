package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// cheap keeps the tests fast; -race makes the real cost very slow.
var cheap = HashParams{Memory: 64, Time: 1, Threads: 1}

const (
	testEmail    = "somchai@example.com"
	testPassword = "correct horse battery staple"
)

// newTestService returns a Service over a new memory repository, and that
// repository. It stops t on failure.
func newTestService(t *testing.T) (*Service, *MemoryRepository) {
	t.Helper()
	repo := NewMemoryRepository()
	s, err := NewService(repo, cheap)
	if err != nil {
		t.Fatal(err)
	}
	return s, repo
}

// registered is newTestService with testEmail already registered.
func registered(t *testing.T) (*Service, *MemoryRepository) {
	t.Helper()
	s, repo := newTestService(t)
	if _, err := s.Register(context.Background(), testEmail, testPassword); err != nil {
		t.Fatal(err)
	}
	return s, repo
}

// mustHash returns the hash of password with cost p, or stops t.
func mustHash(t *testing.T, password string, p HashParams) string {
	t.Helper()
	h, err := hashPassword(password, p)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// assertVerify fails t unless verifying password against hash gives want.
func assertVerify(t *testing.T, hash, password string, want bool) {
	t.Helper()
	got, err := verifyPassword(hash, password)
	if err != nil || got != want {
		t.Errorf("verify = %v, %v; want %v, nil", got, err, want)
	}
}

// TestPasswordHash checks the round trip, the salt and a changed cost.
func TestPasswordHash(t *testing.T) {
	first := mustHash(t, testPassword, cheap)
	assertVerify(t, first, testPassword, true)
	assertVerify(t, first, testPassword+"x", false)
	if first == mustHash(t, testPassword, cheap) {
		t.Error("two hashes of one password are equal: the salt is not used")
	}
	assertVerify(t, mustHash(t, testPassword, HashParams{Memory: 128, Time: 2, Threads: 1}), testPassword, true)
}

// TestVerifyRejectsMalformedHash expects an error, not a panic or a match.
func TestVerifyRejectsMalformedHash(t *testing.T) {
	for _, h := range []string{
		"", "plain", "$argon2id$fixture",
		"$argon2id$v=19$m=64,t=0,p=1$c2FsdA$a2V5",
		"$argon2id$v=19$m=64,t=1,p=1$c2FsdA$",
	} {
		if ok, err := verifyPassword(h, testPassword); ok || err == nil {
			t.Errorf("verifyPassword(%q) = %v, %v; want false and an error", h, ok, err)
		}
	}
}

// TestRegisterValidates checks which inputs are rejected, and for which field.
func TestRegisterValidates(t *testing.T) {
	tests := []struct {
		name, email, password, field string
	}{
		{"not an email", "somchai", testPassword, "email"},
		{"display name", "Somchai <somchai@example.com>", testPassword, "email"},
		{"short password", testEmail, "fourteen chars", "password"},
		{"short in Thai characters", testEmail, strings.Repeat("ก", 14), "password"},
		{"long password", testEmail, strings.Repeat("a", 129), "password"},
	}
	s, _ := newTestService(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := s.Register(context.Background(), tc.email, tc.password)
			assertInvalidField(t, err, tc.field)
		})
	}
}

// assertInvalidField stops t unless err is a validation error whose first
// field is field.
func assertInvalidField(t *testing.T, err error, field string) {
	t.Helper()
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Fields[0].Field != field {
		t.Fatalf("err = %v, want a validation error on %s", err, field)
	}
}

// TestEmailIsNormalized registers once and retries with another spelling.
func TestEmailIsNormalized(t *testing.T) {
	s, _ := registered(t)
	_, err := s.Register(context.Background(), "  SomChai@Example.COM ", testPassword)
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
}

// TestLoginFailuresLookTheSame covers an unknown email and a wrong password.
func TestLoginFailuresLookTheSame(t *testing.T) {
	s, _ := registered(t)
	for _, tc := range [][2]string{{"nobody@example.com", testPassword}, {testEmail, "wrong password entirely"}} {
		if _, _, err := s.Login(context.Background(), tc[0], tc[1]); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("Login(%s) = %v, want ErrInvalidCredentials", tc[0], err)
		}
	}
}

// assertLoggedOut fails t unless token is refused.
func assertLoggedOut(t *testing.T, s *Service, token string) {
	t.Helper()
	if _, err := s.Authenticate(context.Background(), token); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("Authenticate = %v, want ErrUnauthenticated", err)
	}
}

// TestSessionLifecycle logs in, expires, and logs out.
func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s, repo := registered(t)
	start := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return start }

	_, token, err := s.Login(ctx, testEmail, testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, raw := repo.sessions[token.Value]; raw {
		t.Error("the repository holds the raw token")
	}
	if u, err := s.Authenticate(ctx, token.Value); err != nil || u.Email != testEmail {
		t.Fatalf("Authenticate = %q, %v", u.Email, err)
	}

	s.now = func() time.Time { return start.Add(SessionTTL) }
	assertLoggedOut(t, s, token.Value)

	s.now = func() time.Time { return start }
	if err := s.Logout(ctx, token.Value); err != nil {
		t.Fatal(err)
	}
	assertLoggedOut(t, s, token.Value)
}
