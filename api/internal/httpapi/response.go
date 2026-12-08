package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
)

// writeJSON encodes BEFORE touching the ResponseWriter. Once WriteHeader runs
// the status line is gone for good, so an encoding failure afterwards could not
// be turned into a 500 any more.
//
// r supplies the context for logging; status is sent on success; v is the
// value to encode. It returns nothing: the response is written to w.
func (h *handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		h.logger.LogAttrs(r.Context(), slog.LevelError, "encode response",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		writeProblem(w, r, http.StatusInternalServerError, "internal server error", nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
