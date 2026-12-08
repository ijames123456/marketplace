package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Limits of an idempotency key.
const (
	MaxIdempotencyKeyLen = 255
	// IdempotencyTTL is how long a key is remembered. It has to outlast a
	// client's retries, not live forever: every key is a stored row.
	IdempotencyTTL = 24 * time.Hour
)

// Errors of AddProductOnce that the caller can fix.
var (
	ErrInvalidIdempotencyKey = errors.New("invalid idempotency key")
	// ErrIdempotencyKeyReused means a live key came back with different input.
	// Replaying the old result would tell the client that the NEW product was
	// created.
	ErrIdempotencyKeyReused = errors.New("idempotency key reused with different input")
)

// IdempotencyKey identifies one creation request across its retries.
type IdempotencyKey struct {
	Owner       string // scope: two owners may use the same Key independently
	Key         string // chosen by the client
	Fingerprint []byte // SHA-256 of the input, to catch a key used for something else
	Now         time.Time
	ExpiresAt   time.Time
}

// AddProductOnce is AddProduct made safe to repeat: calls with the same owner
// and key create one product, and every one of them returns that product as it
// was when it was created. Only a success is remembered, so a failed call can
// be retried with the same key.
//
// owner is the ID of the caller and key the client's value (1 to
// MaxIdempotencyKeyLen visible ASCII characters). It returns the product and
// whether it is a replay (created by an earlier call). The errors are
// ErrInvalidIdempotencyKey, ErrIdempotencyKeyReused, a *ValidationError, or a
// wrapped ID or Repository error.
func (s *Service) AddProductOnce(ctx context.Context, owner, key string, in NewProduct) (Product, bool, error) {
	if owner == "" {
		// A wiring bug, not a client error: all callers would share one scope.
		return Product{}, false, errors.New("add product once: owner is empty")
	}
	if !validIdempotencyKey(key) {
		return Product{}, false, ErrInvalidIdempotencyKey
	}
	p, err := s.prepare(in)
	if err != nil {
		return Product{}, false, err
	}
	sum, err := fingerprint(p)
	if err != nil {
		return Product{}, false, err
	}
	now := s.now()
	stored, err := s.repo.CreateOnce(ctx, p, IdempotencyKey{
		Owner: owner, Key: key, Fingerprint: sum, Now: now, ExpiresAt: now.Add(IdempotencyTTL),
	})
	if err != nil {
		return Product{}, false, fmt.Errorf("add product once: %w", err)
	}
	// prepare drew a new random ID for this call. Getting another one back means
	// the repository answered from an earlier call, so it needs no extra flag.
	return stored, stored.ID != p.ID, nil
}

// validIdempotencyKey reports whether key has an allowed length and holds only
// visible ASCII (no spaces or control characters).
func validIdempotencyKey(key string) bool {
	if key == "" || len(key) > MaxIdempotencyKeyLen {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < '!' || key[i] > '~' {
			return false
		}
	}
	return true
}

// fingerprint returns the SHA-256 of what the client asked for. It hashes the
// trimmed product, not the raw body, so a retry that only differs in JSON
// spacing or field order still matches. The ID is left out: each attempt draws
// a new one. It returns an error only if encoding fails.
func fingerprint(p Product) ([]byte, error) {
	// An array has no field names, so renaming a Go field cannot change hashes
	// that are already stored.
	b, err := json.Marshal([]any{p.Name, p.Description, p.Price, p.Stock})
	if err != nil {
		return nil, fmt.Errorf("fingerprint product: %w", err)
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}
