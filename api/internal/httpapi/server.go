// Package httpapi is the REST adapter: it translates HTTP into calls on
// catalog.Service and auth.Service and translates the results (and errors) back into HTTP.
// It contains no business rules.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// handler holds what every HTTP handler method needs: the use cases and a
// logger.
type handler struct {
	svc    *catalog.Service
	auth   *auth.Service
	logger *slog.Logger
}

// NewHandler builds the routes and wraps them in middleware.
// svc and authSvc run the use cases, logger receives access and error logs, and
// requestTimeout is the deadline given to every request, and opts add optional
// routes. It returns the complete http.Handler.
func NewHandler(svc *catalog.Service, authSvc *auth.Service, logger *slog.Logger, requestTimeout time.Duration, opts ...Option) http.Handler {
	h := &handler{svc: svc, auth: authSvc, logger: logger}

	// Go 1.22+ ServeMux understands methods and {wildcards} in patterns.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /products", h.listProducts)
	mux.HandleFunc("GET /products/{id}", h.getProduct)
	mux.HandleFunc("POST /products", h.requireUser(h.createProduct))
	mux.HandleFunc("POST /users", h.register)
	mux.HandleFunc("POST /sessions", h.login)
	mux.HandleFunc("DELETE /sessions/current", h.logout)
	mux.HandleFunc("GET /me", h.requireUser(h.me))
	for _, opt := range opts {
		opt(mux)
	}

	// First in the list = outermost. The ID must exist before the logger runs,
	// and the logger must sit outside recoverer so it also records panics as 500.
	return chain(withProblemFallback(mux),
		withRequestID,
		logging(logger),
		recoverer(logger),
		crossOriginProtection(),
		withTimeout(requestTimeout),
	)
}

// health answers GET /healthz with 200 {"status":"ok"}. It writes to w and
// returns nothing.
func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}
