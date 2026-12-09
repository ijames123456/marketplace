// Package accounts serves registration, login, logout and the current user.
package accounts

import (
	"context"
	"net/http"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/httpapi/httpx"
)

// Handler serves the account routes.
type Handler struct {
	auth *auth.Service
	rsp  httpx.Responder
}

// New returns a Handler that runs the use cases of svc and answers through rsp.
func New(svc *auth.Service, rsp httpx.Responder) *Handler {
	return &Handler{auth: svc, rsp: rsp}
}

// Routes adds the account routes to mux. It returns nothing.
func (h *Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /users", h.register)
	mux.HandleFunc("POST /sessions", h.login)
	mux.HandleFunc("DELETE /sessions/current", h.logout)
	mux.HandleFunc("GET /me", h.RequireUser(h.me))
	mux.HandleFunc("POST /agent-tokens", h.RequireUser(h.createAgentToken))
	mux.HandleFunc("DELETE /agent-tokens/{id}", h.RequireUser(h.deleteAgentToken))
}

// SessionCookie is the cookie name. Browsers accept a "__Host-" cookie only if
// it is Secure, has Path=/ and has no Domain, so a sibling subdomain cannot
// plant its own value over ours.
const SessionCookie = "__Host-session"

// newSessionCookie builds the cookie for both login and logout: a browser
// deletes a cookie only when name, path and domain match the one it holds.
// value is the token and maxAge its lifetime in seconds (negative deletes).
// It returns the cookie.
func newSessionCookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     SessionCookie,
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
	c, err := r.Cookie(SessionCookie)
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

// register answers POST /users: 201 with the new user, or a problem. It does
// not log the user in.
func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var req credentialsRequest
	if !h.rsp.ReadBody(w, r, &req) {
		return
	}
	u, err := h.auth.Register(r.Context(), req.Email, req.Password)
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	h.rsp.JSON(w, r, http.StatusCreated, toUserDTO(u))
}

// login answers POST /sessions: 201 with the user and the session cookie, or
// a problem.
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store") // never keep a login in a cache
	var req credentialsRequest
	if !h.rsp.ReadBody(w, r, &req) {
		return
	}
	u, token, err := h.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	// The token goes in the cookie only. In the body, page scripts could read it.
	http.SetCookie(w, newSessionCookie(token.Value, int(auth.SessionTTL/time.Second)))
	h.rsp.JSON(w, r, http.StatusCreated, toUserDTO(u))
}

// logout answers DELETE /sessions/current: 204 and a deleted cookie, also when
// there was no session, or a problem.
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := h.auth.Logout(r.Context(), sessionToken(r)); err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	http.SetCookie(w, newSessionCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

// me answers GET /me with the logged-in user. It must be wrapped in
// RequireUser, which puts the user in the context.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	h.rsp.JSON(w, r, http.StatusOK, toUserDTO(u))
}

// userCtxKey is an unexported type of its own, so no other context value, such
// as the request ID that httpx stores, can use the same key.
type userCtxKey struct{}

// CurrentUser returns the user that RequireUser stored in ctx, and false when
// there is none.
func CurrentUser(ctx context.Context) (auth.User, bool) {
	u, ok := ctx.Value(userCtxKey{}).(auth.User)
	return u, ok
}

// RequireUser lets next run only for a logged-in caller and answers 401 (or
// 500/503) otherwise. It returns the wrapped handler.
func (h *Handler) RequireUser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store") // the answer belongs to one person
		u, err := h.auth.Authenticate(r.Context(), sessionToken(r))
		if err != nil {
			h.rsp.Error(w, r, err)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userCtxKey{}, u)))
	}
}
