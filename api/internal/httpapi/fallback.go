package httpapi

import (
	"net/http"
	"strings"
)

// withProblemFallback replaces ServeMux's plain-text 404 and 405 with Problem
// Details. It asks the mux in advance instead of rewriting its response.
func withProblemFallback(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r) // ServeHTTP, not the returned handler: it fills PathValue
			return
		}
		// No route matched. Does the path exist under another method?
		// A new method in a route (such as OPTIONS) must be added to this list.
		var allowed []string
		for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodPost,
			http.MethodPut, http.MethodPatch, http.MethodDelete} {
			probe := r.Clone(r.Context())
			probe.Method = m
			if _, p := mux.Handler(probe); p != "" {
				allowed = append(allowed, m)
			}
		}
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			writeProblem(w, r, http.StatusMethodNotAllowed, "method not allowed for this path", nil)
			return
		}
		writeProblem(w, r, http.StatusNotFound, "no such route", nil)
	})
}
