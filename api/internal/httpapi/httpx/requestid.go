package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
)

// ---- request ID: a request-scoped value carried in the context -------------

// ctxKey is an unexported type, so no other package can create the same key
// and accidentally overwrite our value (a plain string key could collide).
type ctxKey struct{}

var requestIDKey ctxKey

// RequestID returns the ID that WithRequestID stored in ctx, or "" if none.
// ctx is usually r.Context().
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// WithRequestID always generates its own ID. We deliberately ignore any
// X-Request-ID sent by the client: accepting it would let a caller inject
// arbitrary text into our logs.
//
// next is the wrapped handler. The returned handler sets the X-Request-ID
// header and stores the ID in the request context before calling next.
func WithRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestIDKey, id)))
	})
}

// newRequestID returns 16 random hex characters, or "unknown" if the random
// source fails (a missing ID must not fail the request).
func newRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}
