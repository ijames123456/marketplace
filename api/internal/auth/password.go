package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// HashParams is the cost of argon2id. Higher is slower for us and for anyone
// who steals the hashes and guesses passwords.
type HashParams struct {
	Memory  uint32 // KiB
	Time    uint32 // passes over the memory
	Threads uint8
}

// DefaultHashParams is the OWASP minimum for argon2id (19 MiB, 2 passes).
var DefaultHashParams = HashParams{Memory: 19 * 1024, Time: 2, Threads: 1}

const (
	saltBytes = 16
	keyBytes  = 32
)

var errBadHash = errors.New("stored password hash is malformed")

// hashPassword derives a key from password with a new random salt and cost p.
// It returns a PHC string, $argon2id$v=19$m=..,t=..,p=..$salt$key, which
// carries everything needed to check the password later, or an error when no
// randomness is available.
func hashPassword(password string, p HashParams) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("read salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, keyBytes)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, p.Memory, p.Time, p.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// verifyPassword reports whether password produced encoded. The cost is read
// from encoded, so DefaultHashParams can be raised without breaking old
// users. It returns an error when encoded is not a hash we understand.
func verifyPassword(encoded, password string) (bool, error) {
	p, salt, want, err := parsePHC(encoded)
	if err != nil {
		return false, err
	}
	got := argon2.IDKey([]byte(password), salt, p.Time, p.Memory, p.Threads, uint32(len(want)))
	// == stops at the first different byte, so its duration hints at how much
	// matched. ConstantTimeCompare always looks at every byte.
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// parsePHC splits encoded into its cost, salt and key. It returns errBadHash
// for anything else.
func parsePHC(encoded string) (p HashParams, salt, key []byte, err error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return p, nil, nil, errBadHash
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &p.Memory, &p.Time, &p.Threads); err != nil {
		return p, nil, nil, errBadHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[4])
	key, keyErr := base64.RawStdEncoding.DecodeString(parts[5])
	// argon2.IDKey panics on zero passes or threads, and an empty key would
	// match every password.
	if saltErr != nil || keyErr != nil || len(key) == 0 || p.Time < 1 || p.Threads < 1 {
		return p, nil, nil, errBadHash
	}
	return p, salt, key, nil
}
