package catalog

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// newID returns an unguessable product ID such as "p_9f2c...": 128 random
// bits from the operating system's CSPRNG. The server chooses IDs, never the
// client, so a client cannot overwrite an existing product by sending its ID
// (Repository.Save is an upsert).
//
// It takes no arguments. It returns the new ID, or an error if the CSPRNG fails.
func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate product id: %w", err)
	}
	return "p_" + hex.EncodeToString(b[:]), nil
}
