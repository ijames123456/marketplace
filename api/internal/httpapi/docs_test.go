package httpapi

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestDocs checks that the documentation routes exist only with WithDocs.
// t reports failures; it returns nothing.
func TestDocs(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	// The docs routes never reach a Service, so none is needed.
	off := NewHandler(nil, nil, nil, logger, time.Second)
	on := NewHandler(nil, nil, nil, logger, time.Second, WithDocs([]byte("openapi: 3.1.0")))

	tests := []struct {
		name    string
		handler http.Handler
		path    string
		status  int
		body    string
	}{
		{"page", on, "/docs", http.StatusOK, "swagger-ui"},
		{"spec", on, "/openapi.yaml", http.StatusOK, "openapi: 3.1.0"},
		{"page is off by default", off, "/docs", http.StatusNotFound, "no such route"},
		{"spec is off by default", off, "/openapi.yaml", http.StatusNotFound, "no such route"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tt.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.body) {
				t.Errorf("GET %s = %d %q, want %d containing %q", tt.path, rec.Code, rec.Body.String(), tt.status, tt.body)
			}
		})
	}
}
