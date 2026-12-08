package httpapi

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// sessionCookie is the cookie name. Browsers accept a "__Host-" cookie only if
// it is Secure, has Path=/ and has no Domain, so a sibling subdomain cannot
// plant its own value over ours.
const sessionCookie = "__Host-session"

// newSessionCookie builds the cookie for both login and logout: a browser
// deletes a cookie only when name, path and domain match the one it holds.
// value is the token and maxAge its lifetime in seconds (negative deletes).
// It returns the cookie.
func newSessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,                 // JavaScript cannot read it, so XSS cannot steal it
		Secure:   true,                 // HTTPS only (Chrome and Firefox make an exception for localhost)
		SameSite: http.SameSiteLaxMode, // not sent with cross-site POSTs
	}
}

// sessionToken returns the token in r's cookie, or "" when there is none.
func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// credentialsRequest is the JSON body of POST /users and POST /sessions.
type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// userDTO is what clients see of a user. The password hash is not part of it.
type userDTO struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

// toUserDTO returns the public form of u.
func toUserDTO(u auth.User) userDTO { return userDTO{ID: u.ID, Email: u.Email} }

// readCredentials decodes the body of r. It returns the credentials and true,
// or writes the problem to w and returns false.
func readCredentials(w http.ResponseWriter, r *http.Request) (credentialsRequest, bool) {
	var req credentialsRequest
	err := decodeJSON(w, r, &req)
	var be *bodyError
	if errors.As(err, &be) {
		writeProblem(w, r, be.status, be.msg, nil)
		return req, false
	}
	return req, true
}

// register answers POST /users: 201 with the new user, or a problem. It does
// not log the user in.
func (h *handler) register(w http.ResponseWriter, r *http.Request) {
	req, ok := readCredentials(w, r)
	if !ok {
		return
	}
	u, err := h.auth.Register(r.Context(), req.Email, req.Password)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, http.StatusCreated, toUserDTO(u))
}

// login answers POST /sessions: 201 with the user and the session cookie, or
// a problem.
func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store") // never keep a login in a cache
	req, ok := readCredentials(w, r)
	if !ok {
		return
	}
	u, token, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	// The token goes in the cookie only. In the body, page scripts could read it.
	http.SetCookie(w, newSessionCookie(token.Value, int(auth.SessionTTL/time.Second)))
	h.writeJSON(w, r, http.StatusCreated, toUserDTO(u))
}

// logout answers DELETE /sessions/current: 204 and a deleted cookie, also when
// there was no session, or a problem.
func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.auth.Logout(r.Context(), sessionToken(r)); err != nil {
		h.writeError(w, r, err)
		return
	}
	http.SetCookie(w, newSessionCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

// me answers GET /me with the logged-in user. It must be wrapped in
// requireUser, which puts the user in the context.
func (h *handler) me(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	h.writeJSON(w, r, http.StatusOK, toUserDTO(u))
}

// userCtxKey has its own type. Reusing ctxKey would collide with requestIDKey:
// two values of the same empty struct type are equal keys.
type userCtxKey struct{}

// CurrentUser returns the user that requireUser stored in ctx, and false when
// there is none.
func CurrentUser(ctx context.Context) (auth.User, bool) {
	u, ok := ctx.Value(userCtxKey{}).(auth.User)
	return u, ok
}

// requireUser lets next run only for a logged-in caller and answers 401 (or
// 500/503) otherwise. It returns the wrapped handler.
func (h *handler) requireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store") // the answer belongs to one person
		u, err := h.auth.Authenticate(r.Context(), sessionToken(r))
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userCtxKey{}, u)))
	}
}

// rejectCrossOrigin answers a request that http.CrossOriginProtection refused
// with a 403 problem.
func rejectCrossOrigin(w http.ResponseWriter, r *http.Request) {
	writeProblem(w, r, http.StatusForbidden, "cross-origin request rejected", nil)
}

// crossOriginProtection takes no arguments and returns the CSRF middleware. A
// browser sends our cookie even when another site starts the request; Go 1.25
// refuses such unsafe requests by looking at Sec-Fetch-Site and Origin.
// Clients that are not browsers send neither and pass.
func crossOriginProtection() middleware {
	cop := http.NewCrossOriginProtection()
	cop.SetDenyHandler(http.HandlerFunc(rejectCrossOrigin))
	return cop.Handler
}
