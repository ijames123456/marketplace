package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
)

// issueToken asks POST /agent-tokens (as the logged-in client h) for a token
// with the given JSON body and returns the decoded answer.
func issueToken(t *testing.T, h http.Handler, body string) (id, token string, scopes []string) {
	t.Helper()
	rec := send(h, "POST", "/agent-tokens", body, nil)
	assertStatus(t, rec, http.StatusCreated)
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store: a secret must not be cached", got)
	}
	var out struct {
		ID        string   `json:"id"`
		Token     string   `json:"token"`
		Scopes    []string `json:"scopes"`
		ExpiresAt string   `json:"expires_at"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.Token, "mkt_at_") || out.ID == "" || out.ExpiresAt == "" {
		t.Fatalf("answer = %s", rec.Body)
	}
	return out.ID, out.Token, out.Scopes
}

// TestAgentTokenNeedsASession checks that nothing but a session cookie issues
// or revokes a token: not a missing cookie, and not an agent token itself.
func TestAgentTokenNeedsASession(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	const body = `{"name":"helper","scopes":["cart:read"]}`
	assertStatus(t, send(h, "POST", "/agent-tokens", body, nil), http.StatusUnauthorized)
	assertStatus(t, send(h, "DELETE", "/agent-tokens/at_1", "", nil), http.StatusUnauthorized)

	// An agent token sent as a bearer token (or as a cookie value) is no login:
	// an agent must not be able to mint another token or widen its own scopes.
	in := loggedIn(t, h)
	_, token, _ := issueToken(t, in, body)
	assertStatus(t, sendBearer(h, "POST", "/agent-tokens", body, token), http.StatusUnauthorized)
	asCookie := &http.Cookie{Name: sessionCookie, Value: token}
	assertStatus(t, send(h, "POST", "/agent-tokens", body, asCookie), http.StatusUnauthorized)
}

// sendBearer is send with an Authorization header instead of a cookie.
func sendBearer(h http.Handler, method, target, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestAgentTokenRequestShape checks the body rules and that the token is shown
// with exactly the scopes asked for.
func TestAgentTokenRequestShape(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	in := loggedIn(t, h)
	_, _, scopes := issueToken(t, in, `{"name":"helper","scopes":["cart:write","cart:read"]}`)
	if strings.Join(scopes, ",") != "cart:read,cart:write" {
		t.Errorf("scopes = %v", scopes)
	}
	for name, body := range map[string]string{
		"unknown scope": `{"name":"x","scopes":["root"]}`,
		"no scopes":     `{"name":"x","scopes":[]}`,
		"blank name":    `{"name":" ","scopes":["cart:read"]}`,
	} {
		if rec := send(in, "POST", "/agent-tokens", body, nil); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: status %d, want 422", name, rec.Code)
		}
	}
	// A body cannot claim an owner or an expiry: unknown fields are refused.
	if rec := send(in, "POST", "/agent-tokens", `{"name":"x","scopes":["cart:read"],"user_id":"u_other"}`, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("user_id in the body: status %d, want 400", rec.Code)
	}
}

// cappedTokens is a user store that always says the user holds too many agent
// tokens.
type cappedTokens struct{ auth.Repository }

// CreateAgentToken ignores its arguments and returns auth.ErrTooManyAgentTokens.
func (cappedTokens) CreateAgentToken(context.Context, auth.AgentToken, int, time.Time) error {
	return auth.ErrTooManyAgentTokens
}

// TestAgentTokenCap checks that the 21st live token is refused with 409 and
// that revoking one makes room again.
func TestAgentTokenCap(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	in := loggedIn(t, h)
	const body = `{"name":"helper","scopes":["cart:read"]}`
	first, _, _ := issueToken(t, in, body)
	for range auth.MaxAgentTokens - 1 {
		issueToken(t, in, body)
	}
	rec := send(in, "POST", "/agent-tokens", body, nil)
	assertStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), "revoke one first") {
		t.Errorf("body = %s, want a hint to revoke one", rec.Body)
	}
	assertStatus(t, send(in, "DELETE", "/agent-tokens/"+first, "", nil), http.StatusNoContent)
	issueToken(t, in, body)
}

// secondUserCookie registers and logs in a second user on h and returns the
// cookie.
func secondUserCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	const bob = `{"email":"bob@example.com","password":"correct horse battery staple"}`
	assertStatus(t, send(h, "POST", "/users", bob, nil), http.StatusCreated)
	rec := send(h, "POST", "/sessions", bob, nil)
	assertStatus(t, rec, http.StatusCreated)
	return onlyCookie(t, rec)
}

// TestRevokeAnswersTheSameForEveryone checks DELETE /agent-tokens/{id} is 204
// for another user, the owner and a repeat, so the status reveals nothing
// about other people's tokens. That only the owner's call has an effect is
// proved in internal/auth (TestRevokeAgentToken).
func TestRevokeAnswersTheSameForEveryone(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	owner := loggedIn(t, h)
	id, _, _ := issueToken(t, owner, `{"name":"helper","scopes":["cart:read"]}`)

	other := secondUserCookie(t, h)
	assertStatus(t, send(h, "DELETE", "/agent-tokens/"+id, "", other), http.StatusNoContent)
	assertStatus(t, send(owner, "DELETE", "/agent-tokens/"+id, "", nil), http.StatusNoContent)
	assertStatus(t, send(owner, "DELETE", "/agent-tokens/"+id, "", nil), http.StatusNoContent)
}
