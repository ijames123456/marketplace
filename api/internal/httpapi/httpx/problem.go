// Package httpx holds the HTTP helpers that every handler package shares:
// request IDs, strict body decoding, responses and the error mapping.
package httpx

import (
	"encoding/json"
	"net/http"
)

// Problem is an RFC 9457 "Problem Details" body. Every error response of the
// API uses this one shape, so Web clients and external AI agents can parse
// failures the same way everywhere.
//
// RFC 9457 allows extension members: "errors" and "request_id" are ours.
type Problem struct {
	Type      string         `json:"type"` // "about:blank" = "no more specific type than the status"
	Title     string         `json:"title"`
	Status    int            `json:"status"`
	Detail    string         `json:"detail,omitempty"`
	Errors    []FieldProblem `json:"errors,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
}

// FieldProblem is one entry of the "errors" extension: which field is wrong
// and why.
type FieldProblem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// WriteProblem sends a problem response. detail must be safe to show to
// any caller: never put internal error text in it.
//
// r supplies the request ID; status is the HTTP status; fields may be nil.
// It returns nothing: the response is written to w.
func WriteProblem(w http.ResponseWriter, r *http.Request, status int, detail string, fields []FieldProblem) {
	body, err := json.Marshal(Problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Detail:    detail,
		Errors:    fields,
		RequestID: RequestID(r.Context()),
	})
	if err != nil { // cannot happen with these field types, but never ignore an error silently
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = w.Write(append(body, '\n')) // the client may be gone; nothing useful to do on error
}
