package mcpapi

import (
	"errors"
	"log/slog"
	"runtime/debug"

	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/cursor"
)

// errInternal is the only text a client ever sees for an unexpected failure.
// The real error goes to the log: it may name SQL, tables or paths.
var errInternal = errors.New("internal error: try again later")

// errBadCursor tells the caller how to fix a cursor it made up.
var errBadCursor = errors.New(`"cursor" is not valid: use the next_cursor value of a previous result`)

// recoverTool turns a panic in a tool handler into errInternal. The SDK runs
// each handler in its own goroutine, outside net/http's per-request recover,
// so an unrecovered panic would end the whole process, REST included.
//
// It must be deferred directly by the handler. tool names the tool for the
// log; errp points at the handler's named error result, which is set only when
// a panic happened. The panic value is logged, never sent to the client.
func recoverTool(logger *slog.Logger, tool string, errp *error) {
	if r := recover(); r != nil {
		// The stack stays in the server log; the client only gets errInternal.
		logger.Error("mcp tool panicked", "tool", tool, "panic", r, "stack", string(debug.Stack()))
		*errp = errInternal
	}
}

// toolError turns err from the Service into an error that is safe to show to
// the model. The SDK packs the returned error's text into a tool result with
// isError set (a tool error, which the model can read and correct), instead of
// a protocol error (which the model never sees).
//
// err is what the Service or cursor package returned; logger records anything
// unexpected; tool names the tool for the log. A *ValidationError, ErrNotFound
// and cursor.ErrBad keep a message because the caller can act on it;
// everything else becomes errInternal.
func toolError(logger *slog.Logger, tool string, err error) error {
	var verr *catalog.ValidationError
	switch {
	case errors.As(err, &verr):
		return verr // its text lists only field names and rules
	case errors.Is(err, catalog.ErrNotFound):
		return catalog.ErrNotFound
	case errors.Is(err, cursor.ErrBad):
		return errBadCursor
	}
	logger.Error("mcp tool failed", "tool", tool, "error", err)
	return errInternal
}
