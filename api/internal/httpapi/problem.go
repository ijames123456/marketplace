package httpapi

import (
	"encoding/json"
	"net/http"
)

// problem is an RFC 9457 "Problem Details" body. Every error response of the
// API uses this one shape, so Web clients and external AI agents can parse
// failures the same way everywhere.
//
// RFC 9457 allows extension members: "errors" and "request_id" are ours.
type problem struct {
	Type      string         `json:"type"` // "about:blank" = "no more specific type than the status"
	Title     string         `json:"title"`
	Status    int            `json:"status"`
	Detail    string         `json:"detail,omitempty"`
	Errors    []fieldProblem `json:"errors,omitempty"`
	RequestID string         `json:"request_id,omitempty"`
}

// fieldProblem is one entry of the "errors" extension: which field is wrong
// and why.
type fieldProblem struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// writeProblem sends a problem response. detail must be safe to show to
// any caller: never put internal error text in it.
//
// r supplies the request ID; status is the HTTP status; fields may be nil.
// It returns nothing: the response is written to w.
func writeProblem(w http.ResponseWriter, r *http.Request, status int, detail string, fields []fieldProblem) {
	body, err := json.Marshal(problem{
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
