package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// SessionTTL is the absolute lifetime of a login. Using the site does not
	// extend it.
	SessionTTL = 7 * 24 * time.Hour

	minPasswordLength = 15 // characters: the NIST SP 800-63B minimum without a second factor
	maxPasswordLength = 128
	maxEmailLength    = 254
)

// SessionToken is what the client gets after logging in. Value is the only
// copy of the token: the server keeps its hash.
type SessionToken struct {
	Value     string
	ExpiresAt time.Time
}

// Service holds the use cases. Errors it returns never contain the email, the
// password or the token, because errors end up in logs.
type Service struct {
	repo   Repository
	params HashParams
	now    func() time.Time // replaced in tests to check expiry
	// dummyHash is verified when the email is unknown, so that case takes as
	// long as a wrong password and timing does not reveal who is registered.
	dummyHash string
}

// NewService builds a Service on repo that hashes new passwords with cost p.
// It returns an error when no randomness is available.
func NewService(repo Repository, p HashParams) (*Service, error) {
	dummy, err := hashPassword("no user has this password", p)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, params: p, now: time.Now, dummyHash: dummy}, nil
}

// normalizeEmail returns email trimmed and lower-cased, so that one person
// cannot register twice by changing case.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// validate checks a normalized email and a password. It returns a
// *ValidationError listing every problem, or nil.
func validate(email, password string) error {
	var fields []FieldError
	addr, err := mail.ParseAddress(email)
	// ParseAddress also accepts "Name <a@b>"; only the bare address is wanted.
	if err != nil || addr.Address != email || utf8.RuneCountInString(email) > maxEmailLength {
		fields = append(fields, FieldError{"email", fmt.Sprintf("must be an email address of at most %d characters", maxEmailLength)})
	}
	// Characters, not bytes: one Thai letter is three bytes.
	if n := utf8.RuneCountInString(password); n < minPasswordLength || n > maxPasswordLength {
		fields = append(fields, FieldError{"password", fmt.Sprintf("must be %d to %d characters", minPasswordLength, maxPasswordLength)})
	}
	if fields != nil {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// Register creates a user. It returns the user, a *ValidationError,
// ErrEmailTaken or a storage error. It does not log the user in.
func (s *Service) Register(ctx context.Context, email, password string) (User, error) {
	email = normalizeEmail(email)
	if err := validate(email, password); err != nil {
		return User{}, err
	}
	id, err := newUserID()
	if err != nil {
		return User{}, err
	}
	hash, err := hashPassword(password, s.params)
	if err != nil {
		return User{}, err
	}
	u := User{ID: id, Email: email, PasswordHash: hash}
	if err := s.repo.CreateUser(ctx, u); err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

// Login checks the password and opens a session. It returns the user and the
// new token, ErrInvalidCredentials, or a storage error.
func (s *Service) Login(ctx context.Context, email, password string) (User, SessionToken, error) {
	u, err := s.checkPassword(ctx, normalizeEmail(email), password)
	if err != nil {
		return User{}, SessionToken{}, err
	}
	value, err := newToken()
	if err != nil {
		return User{}, SessionToken{}, err
	}
	token := SessionToken{Value: value, ExpiresAt: s.now().Add(SessionTTL)}
	session := Session{TokenHash: hashToken(value), UserID: u.ID, ExpiresAt: token.ExpiresAt}
	if err := s.repo.CreateSession(ctx, session); err != nil {
		return User{}, SessionToken{}, fmt.Errorf("create session: %w", err)
	}
	return u, token, nil
}

// checkPassword returns the user that email and password identify,
// ErrInvalidCredentials, or a storage error. email is already normalized.
func (s *Service) checkPassword(ctx context.Context, email, password string) (User, error) {
	// A password longer than any we accept cannot match; do not spend on it.
	if utf8.RuneCountInString(password) > maxPasswordLength {
		return User{}, ErrInvalidCredentials
	}
	u, findErr := s.repo.UserByEmail(ctx, email)
	unknown := errors.Is(findErr, ErrNotFound)
	if findErr != nil && !unknown {
		return User{}, fmt.Errorf("find user: %w", findErr)
	}
	hash := u.PasswordHash
	if unknown {
		hash = s.dummyHash
	}
	ok, err := verifyPassword(hash, password)
	if err != nil {
		return User{}, err
	}
	if !ok || unknown {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

// Authenticate returns the user who owns token, ErrUnauthenticated, or a
// storage error.
func (s *Service) Authenticate(ctx context.Context, token string) (User, error) {
	if token == "" || len(token) > maxTokenLength {
		return User{}, ErrUnauthenticated
	}
	u, err := s.repo.UserBySession(ctx, hashToken(token), s.now())
	if errors.Is(err, ErrNotFound) {
		return User{}, ErrUnauthenticated
	}
	if err != nil {
		return User{}, fmt.Errorf("find session: %w", err)
	}
	return u, nil
}

// Logout ends the session of token. An unknown or empty token is not an error.
// It returns a storage error or nil.
func (s *Service) Logout(ctx context.Context, token string) error {
	if token == "" || len(token) > maxTokenLength {
		return nil
	}
	if err := s.repo.DeleteSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// newUserID takes no arguments and returns "u_" plus 128 random bits, or an
// error when no randomness is available.
func newUserID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read user id: %w", err)
	}
	return "u_" + hex.EncodeToString(b), nil
}
