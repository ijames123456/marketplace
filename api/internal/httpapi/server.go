// Package httpapi is the REST adapter: it translates HTTP into calls on
// catalog.Service, auth.Service and cart.Service and translates the results (and errors) back into HTTP.
// It contains no business rules.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/httpapi/accounts"
	"github.com/ijames123456/marketplace/api/internal/httpapi/carts"
	"github.com/ijames123456/marketplace/api/internal/httpapi/httpx"
	"github.com/ijames123456/marketplace/api/internal/httpapi/products"
)

// NewHandler builds the routes and wraps them in middleware.
// svc, authSvc and cartSvc run the use cases, logger receives access and error
// logs, requestTimeout is the deadline given to every request, and opts add
// optional routes. It returns the complete http.Handler.
func NewHandler(svc *catalog.Service, authSvc *auth.Service, cartSvc *cart.Service, logger *slog.Logger, requestTimeout time.Duration, opts ...Option) http.Handler {
	rsp := httpx.Responder{Logger: logger}
	account := accounts.New(authSvc, rsp)

	// Go 1.22+ ServeMux understands methods and {wildcards} in patterns.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health(rsp))
	products.New(svc, rsp, currentUserID).Routes(mux, account.RequireUser)
	account.Routes(mux)
	carts.New(cartSvc, rsp, currentUserID).Routes(mux, account.RequireUser)
	for _, opt := range opts {
		opt(mux)
	}

	// First in the list = outermost. The ID must exist before the logger runs,
	// and the logger must sit outside recoverer so it also records panics as 500.
	return chain(withProblemFallback(mux),
		httpx.WithRequestID,
		logging(logger),
		recoverer(logger),
		crossOriginProtection(),
		withTimeout(requestTimeout),
	)
}

// health returns the handler of GET /healthz, which answers 200
// {"status":"ok"} through rsp.
func health(rsp httpx.Responder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rsp.JSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
	}
}

// currentUserID returns the ID of the user that RequireUser stored in ctx, or
// "" when there is none.
func currentUserID(ctx context.Context) string {
	u, _ := accounts.CurrentUser(ctx)
	return u.ID
}
