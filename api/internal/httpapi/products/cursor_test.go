package products

import (
	"errors"
	"strings"
	"testing"
)

// TestCursorRoundTrip checks that decodeCursor(encodeCursor(id)) == id for
// short, real and Thai IDs. t is the test; it returns nothing.
func TestCursorRoundTrip(t *testing.T) {
	for _, id := range []string{"p1", "p_5bdaf80c6c1b4c677871ef3790c63122", "ก-ไทย"} {
		assertCursorRoundTrip(t, id)
	}
}

// assertCursorRoundTrip reports, through t, an id that does not survive
// encodeCursor followed by decodeCursor.
func assertCursorRoundTrip(t *testing.T, id string) {
	t.Helper()
	got, err := decodeCursor(encodeCursor(id))
	if err != nil || got != id {
		t.Errorf("round trip of %q = %q, %v", id, got, err)
	}
}

// TestDecodeCursorLengthLimit checks that a 64-byte cursor ID is accepted and
// a 65-byte one is errBadCursor. t is the test; it returns nothing.
func TestDecodeCursorLengthLimit(t *testing.T) {
	if _, err := decodeCursor(encodeCursor(strings.Repeat("a", 64))); err != nil {
		t.Errorf("64 bytes: %v", err)
	}
	if _, err := decodeCursor(encodeCursor(strings.Repeat("a", 65))); !errors.Is(err, errBadCursor) {
		t.Errorf("65 bytes: err = %v, want errBadCursor", err)
	}
}
