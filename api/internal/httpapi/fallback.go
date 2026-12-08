package httpapi

import (
	"net/http"
	"slices"
	"strings"

	"github.com/ijames123456/marketplace/api/internal/httpapi/httpx"
)

// withProblemFallback replaces ServeMux's plain-text 404 and 405 with Problem
// Details. It asks the mux in advance instead of rewriting its response.
// mux holds the real routes; the returned handler serves them, or a problem
// response when no route matches.
func withProblemFallback(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r) // ServeHTTP, not the returned handler: it fills PathValue
			return
		}
		// No route matched. Does the path exist under another method?
		allowed := allowedMethods(mux, r)
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			httpx.WriteProblem(w, r, http.StatusMethodNotAllowed, "method not allowed for this path", nil)
			return
		}
		httpx.WriteProblem(w, r, http.StatusNotFound, "no such route", nil)
	})
}

// allowedMethods returns the methods, in a fixed order, for which mux has a
// route matching r's path. The result is empty when the path is unknown.
func allowedMethods(mux *http.ServeMux, r *http.Request) []string {
	// A new method in a route (such as OPTIONS) must be added to this list.
	candidates := []string{http.MethodGet, http.MethodHead, http.MethodPost,
		http.MethodPut, http.MethodPatch, http.MethodDelete}
	// DeleteFunc keeps the order and avoids an if nested inside a loop.
	return slices.DeleteFunc(candidates, func(m string) bool { return !routeExists(mux, r, m) })
}

// routeExists reports whether mux has a route for r's path with the given
// method. r itself is not changed: a clone carries the other method.
func routeExists(mux *http.ServeMux, r *http.Request, method string) bool {
	probe := r.Clone(r.Context())
	probe.Method = method
	_, p := mux.Handler(probe)
	return p != ""
}
