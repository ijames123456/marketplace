// Package auth owns users, passwords and sessions. It knows nothing about
// HTTP, cookies or the database, and nothing about the catalog.
package auth

import "time"

// User is a person who can log in. PasswordHash is a PHC string (see
// password.go); the password itself is never stored.
type User struct {
	ID           string
	Email        string
	PasswordHash string
}

// Session is one login. Only the SHA-256 of the token is kept: whoever reads
// the storage (a leaked backup, for example) cannot log in with what they find.
type Session struct {
	TokenHash []byte
	UserID    string
	ExpiresAt time.Time
}
