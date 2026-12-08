package httpapi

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

var errBadCursor = errors.New("bad cursor")

// maxCursorBytes bounds the decoded cursor. Our IDs are 34 bytes.
const maxCursorBytes = 64

func encodeCursor(afterID string) string {
	if afterID == "" {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(afterID))
}

func decodeCursor(cursor string) (string, error) {
	if cursor == "" {
		return "", nil // no cursor = first page
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil || len(b) == 0 || len(b) > maxCursorBytes {
		return "", errBadCursor
	}
	return string(b), nil
}
