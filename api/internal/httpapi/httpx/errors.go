package httpx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// ---- error -> HTTP mapping --------------------------------------------------

// publicFieldName maps domain field names to the names clients actually send.
var publicFieldName = map[string]string{
	"price":     "price_satang",
	"query":     "q",
	"min_price": "min_price_satang",
	"max_price": "max_price_satang",
}

// Error is the ONE place where domain errors become HTTP responses.
// The order of the cases matters: most specific first.
//
// r supplies the context and request ID; err is the error from the Service.
// It writes the response to w (nothing for a cancelled client) and returns
// nothing.
func (rs Responder) Error(w http.ResponseWriter, r *http.Request, err error) {
	var ve *catalog.ValidationError
	var ave *auth.ValidationError
	switch {
	case errors.As(err, &ve):
		WriteProblem(w, r, http.StatusUnprocessableEntity, "the request is well-formed but breaks validation rules", toFieldProblems(ve.Fields))

	case errors.As(err, &ave):
		WriteProblem(w, r, http.StatusUnprocessableEntity, "the request is well-formed but breaks validation rules", toAuthFieldProblems(ave.Fields))

	case errors.Is(err, auth.ErrEmailTaken):
		WriteProblem(w, r, http.StatusConflict, "this email is already registered", nil)

	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteProblem(w, r, http.StatusUnauthorized, "wrong email or password", nil)

	case errors.Is(err, auth.ErrUnauthenticated):
		WriteProblem(w, r, http.StatusUnauthorized, "log in first", nil)

	case errors.Is(err, auth.ErrTooManyAgentTokens):
		WriteProblem(w, r, http.StatusConflict,
			fmt.Sprintf("you already hold %d agent tokens: revoke one first", auth.MaxAgentTokens), nil)

	case errors.Is(err, catalog.ErrInvalidIdempotencyKey):
		WriteProblem(w, r, http.StatusBadRequest,
			fmt.Sprintf("send one Idempotency-Key header of 1 to %d visible ASCII characters", catalog.MaxIdempotencyKeyLen), nil)

	case errors.Is(err, catalog.ErrIdempotencyKeyReused):
		WriteProblem(w, r, http.StatusUnprocessableEntity, "this Idempotency-Key was already used with a different request", nil)

	case errors.Is(err, catalog.ErrNotFound):
		WriteProblem(w, r, http.StatusNotFound, "product not found", nil)

	case errors.Is(err, catalog.ErrInsufficientStock):
		// The web UI matches this text: 409 can mean more than one thing.
		WriteProblem(w, r, http.StatusConflict, "not enough stock", nil)

	case errors.Is(err, cart.ErrCartFull):
		WriteProblem(w, r, http.StatusConflict, "cart is full", nil)

	case errors.Is(err, context.DeadlineExceeded):
		rs.Logger.LogAttrs(r.Context(), slog.LevelWarn, "request timed out",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		WriteProblem(w, r, http.StatusServiceUnavailable, "the server could not answer in time, please retry", nil)

	case errors.Is(err, context.Canceled):
		// The client hung up. Nobody is listening, so write nothing.
		rs.Logger.LogAttrs(r.Context(), slog.LevelInfo, "client cancelled request",
			slog.String("request_id", RequestID(r.Context())))

	default:
		// Unknown failure: the full error goes to the log, the client gets a
		// generic message. Internal text (SQL, hostnames, file paths) must never leak.
		rs.Logger.LogAttrs(r.Context(), slog.LevelError, "unhandled error",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		WriteProblem(w, r, http.StatusInternalServerError, "internal server error", nil)
	}
}

// toFieldProblems converts domain field errors into the public "errors"
// entries, renaming fields to what clients send. It returns a slice of the
// same length and order.
func toFieldProblems(fields []catalog.FieldError) []FieldProblem {
	out := make([]FieldProblem, len(fields))
	for i, f := range fields {
		out[i] = FieldProblem{Field: publicName(f.Field), Message: f.Message}
	}
	return out
}

// toAuthFieldProblems is toFieldProblems for auth errors, whose field names
// are already the public ones. It returns a slice of the same length and order.
func toAuthFieldProblems(fields []auth.FieldError) []FieldProblem {
	out := make([]FieldProblem, len(fields))
	for i, f := range fields {
		out[i] = FieldProblem{Field: f.Field, Message: f.Message}
	}
	return out
}

// publicName returns the client-facing name of a domain field, or the field
// itself when both names are the same.
func publicName(field string) string {
	if pub, ok := publicFieldName[field]; ok {
		return pub
	}
	return field
}
