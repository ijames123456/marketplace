package cursor

import (
	"errors"
	"strings"
	"testing"
)

// TestRoundTrip checks that Decode(Encode(id)) == id for
// short, real and Thai IDs. t is the test; it returns nothing.
func TestRoundTrip(t *testing.T) {
	for _, id := range []string{"p1", "p_5bdaf80c6c1b4c677871ef3790c63122", "ก-ไทย"} {
		assertRoundTrip(t, id)
	}
}

// assertRoundTrip reports, through t, an id that does not survive
// Encode followed by Decode.
func assertRoundTrip(t *testing.T, id string) {
	t.Helper()
	got, err := Decode(Encode(id))
	if err != nil || got != id {
		t.Errorf("round trip of %q = %q, %v", id, got, err)
	}
}

// TestDecodeLengthLimit checks that a 64-byte cursor ID is accepted and
// a 65-byte one is ErrBad. t is the test; it returns nothing.
func TestDecodeLengthLimit(t *testing.T) {
	if _, err := Decode(Encode(strings.Repeat("a", 64))); err != nil {
		t.Errorf("64 bytes: %v", err)
	}
	if _, err := Decode(Encode(strings.Repeat("a", 65))); !errors.Is(err, ErrBad) {
		t.Errorf("65 bytes: err = %v, want ErrBad", err)
	}
}
