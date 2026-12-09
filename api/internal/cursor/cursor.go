// Package cursor encodes and decodes the opaque pagination cursor shared by
// every adapter (REST, MCP), so all of them hand out the same bookmark.
package cursor

import (
	"encoding/base64"
	"errors"
)

// A cursor is the pagination "bookmark" a client sends back to get the next
// page. It is OPAQUE on purpose: clients must treat it as a meaningless string,
// so we stay free to change what is inside it (today: the last product ID;
// later maybe a sort key too) without breaking anyone.
//
// base64url is only packaging, NOT protection. A client can decode, edit and
// re-encode it. That is harmless here because a cursor only says "continue
// after this ID", which the client could ask for anyway. If a cursor ever
// carried anything that must not be tampered with, it would have to be signed.

// ErrBad reports a cursor that Decode cannot accept.
var ErrBad = errors.New("bad cursor")

// maxCursorBytes bounds the decoded cursor. Our IDs are 34 bytes.
const maxCursorBytes = 64

// Encode packs afterID (the last product ID of a page) into an opaque
// cursor. It returns "" for an empty afterID, meaning "no next page".
func Encode(afterID string) string {
	if afterID == "" {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(afterID))
}

// Decode unpacks a cursor made by Encode. It returns the product
// ID to continue after ("" for an empty cursor = first page), or ErrBad
// when cursor is not base64url, is empty after decoding, or is too long.
func Decode(cursor string) (string, error) {
	if cursor == "" {
		return "", nil // no cursor = first page
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(b) == 0 || len(b) > maxCursorBytes {
		return "", ErrBad
	}
	return string(b), nil
}
