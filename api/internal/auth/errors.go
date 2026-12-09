package auth

import (
	"errors"
	"strings"
)

var (
	// ErrNotFound is the repository's "no such row".
	ErrNotFound = errors.New("not found")
	// ErrEmailTaken means a user with that email already exists.
	ErrEmailTaken = errors.New("email already registered")
	// ErrInvalidCredentials covers an unknown email AND a wrong password, so a
	// caller cannot learn which of the two happened.
	ErrInvalidCredentials = errors.New("invalid credentials")
	// ErrUnauthenticated means the token is missing, unknown or expired.
	ErrUnauthenticated = errors.New("not logged in")
	// ErrTooManyAgentTokens means the user already holds MaxAgentTokens live
	// agent tokens and must revoke one before issuing another.
	ErrTooManyAgentTokens = errors.New("too many agent tokens")
)

// FieldError says what is wrong with one input field.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError lists every invalid field. It repeats the catalog type on
// purpose: auth must not depend on the product domain.
type ValidationError struct {
	Fields []FieldError
}

// Error takes no arguments and returns all field problems as one line.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Message
	}
	return "validation failed: " + strings.Join(parts, "; ")
}
