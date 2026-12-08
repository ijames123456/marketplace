package httpx

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
)

// Responder writes responses and logs the failures behind them.
type Responder struct {
	Logger *slog.Logger // receives internal error text, which clients never see
}

// JSON encodes BEFORE touching the ResponseWriter. Once WriteHeader runs
// the status line is gone for good, so an encoding failure afterwards could not
// be turned into a 500 any more.
//
// r supplies the context for logging; status is sent on success; v is the
// value to encode. It returns nothing: the response is written to w.
func (rs Responder) JSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		rs.Logger.LogAttrs(r.Context(), slog.LevelError, "encode response",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		WriteProblem(w, r, http.StatusInternalServerError, "internal server error", nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
