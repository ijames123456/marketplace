package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const (
	tokenBytes = 32
	// maxTokenLength rejects junk before hashing it; a real token is 43 long.
	maxTokenLength = 64
)

// newToken takes no arguments and returns 256 random bits as text that is safe
// inside a cookie, or an error when no randomness is available.
func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// hashToken returns the SHA-256 of token, which is what gets stored. A fast
// hash is enough here: 256 random bits cannot be guessed, unlike a password.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
