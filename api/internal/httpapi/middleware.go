package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

// middleware wraps a handler with extra behaviour.
type middleware func(http.Handler) http.Handler

// chain applies middlewares so that the FIRST one in the list is the OUTERMOST.
// h is the innermost handler; it returns h wrapped by every mws entry.
func chain(h http.Handler, mws ...middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// ---- request ID: a request-scoped value carried in the context -------------

// ctxKey is an unexported type, so no other package can create the same key
// and accidentally overwrite our value (a plain string key could collide).
type ctxKey struct{}

var requestIDKey ctxKey

// RequestID returns the ID that withRequestID stored in ctx, or "" if none.
// ctx is usually r.Context().
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

// withRequestID always generates its own ID. We deliberately ignore any
// X-Request-ID sent by the client: accepting it would let a caller inject
// arbitrary text into our logs.
//
// next is the wrapped handler. The returned handler sets the X-Request-ID
// header and stores the ID in the request context before calling next.
func withRequestID(next http.Handler) http.Handler {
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

// ---- access log -------------------------------------------------------------

// statusRecorder remembers the status code so the logger can report it.
// It EMBEDS http.ResponseWriter (composition instead of inheritance): every
// method we do not override is forwarded automatically.
type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

// WriteHeader records the first status code and passes code on to the real
// writer. It returns nothing.
func (s *statusRecorder) WriteHeader(code int) {
	if !s.wroteHeader {
		s.status = code
		s.wroteHeader = true
	}
	s.ResponseWriter.WriteHeader(code)
}

// Write passes b to the real writer and returns its byte count and error.
func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wroteHeader = true // an implicit 200 is sent on first Write
	return s.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the real writer (Flush, deadlines).
// It takes no arguments and returns the embedded http.ResponseWriter.
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// logging returns a middleware that writes one access-log line per request
// to logger: method, path, status, duration and request ID.
func logging(logger *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			serveAndLog(logger, next, w, r)
		})
	}
}

// serveAndLog calls next with w and r, then logs the request to logger with
// the status next actually sent. It returns nothing.
func serveAndLog(logger *slog.Logger, next http.Handler, w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	next.ServeHTTP(rec, r)
	// Log the path only, never the query string: queries can carry
	// tokens or personal data.
	logger.LogAttrs(r.Context(), slog.LevelInfo, "request",
		slog.String("method", r.Method),
		slog.String("path", r.URL.Path),
		slog.Int("status", rec.status),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		slog.String("request_id", RequestID(r.Context())),
	)
}

// ---- panic recovery ---------------------------------------------------------

// recoverer turns a panic in a handler into a 500 so one bad request cannot
// kill the whole process. The stack goes to the log; the client sees nothing.
// logger receives the panic value and stack; it returns the middleware.
func recoverer(logger *slog.Logger) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer recoverPanic(logger, w, r)
			next.ServeHTTP(w, r)
		})
	}
}

// recoverPanic must be called with defer: recover only works when it is
// called directly by the deferred function, and here recoverPanic IS that
// function. If the handler panicked, it logs the panic to logger and writes a
// 500 problem to w; with no panic it does nothing. It returns nothing.
func recoverPanic(logger *slog.Logger, w http.ResponseWriter, r *http.Request) {
	v := recover()
	if v == nil {
		return
	}
	if v == http.ErrAbortHandler { // net/http uses this panic on purpose
		panic(v)
	}
	logger.LogAttrs(r.Context(), slog.LevelError, "panic in handler",
		slog.Any("panic", v),
		slog.String("stack", string(debug.Stack())),
		slog.String("request_id", RequestID(r.Context())),
	)
	writeProblem(w, r, http.StatusInternalServerError, "internal server error", nil)
}

// ---- timeout ----------------------------------------------------------------

// withTimeout gives every request a deadline. It only works because the code
// below (Service -> Repository -> database later) passes ctx along and
// checks it: context cancellation is cooperative, nothing is killed.
// d is the time each request may take; it returns the middleware.
func withTimeout(d time.Duration) middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel() // always release the timer, even when the handler finishes early
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
