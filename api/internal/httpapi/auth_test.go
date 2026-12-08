package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// credentials is the body used by the auth tests: a valid new user.
const credentials = `{"email":"somchai@example.com","password":"correct horse battery staple"}`

// send runs one request against h. body is sent as JSON when it is not empty;
// cookie may be nil. It returns the recorded response.
func send(h http.Handler, method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// assertStatus stops t unless rec has the status want.
func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body: %s", rec.Code, want, rec.Body)
	}
}

// onlyCookie returns the single cookie rec sets, or stops t.
func onlyCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("got %d cookies, want 1", len(cookies))
	}
	return cookies[0]
}

// loginCookie registers the test user on h, logs in and returns the cookie.
func loginCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	assertStatus(t, send(h, "POST", "/users", credentials, nil), http.StatusCreated)
	rec := send(h, "POST", "/sessions", credentials, nil)
	assertStatus(t, rec, http.StatusCreated)
	return onlyCookie(t, rec)
}

// withCookie returns h as seen by a client that always sends c.
func withCookie(h http.Handler, c *http.Cookie) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.AddCookie(c)
		h.ServeHTTP(w, r)
	})
}

// loggedIn returns h with the test user registered and logged in.
func loggedIn(t *testing.T, h http.Handler) http.Handler {
	t.Helper()
	return withCookie(h, loginCookie(t, h))
}

// assertProtected fails t unless c has every attribute the session cookie
// needs.
func assertProtected(t *testing.T, c *http.Cookie) {
	t.Helper()
	if c.Name != sessionCookie || c.Path != "/" || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Domain != "" {
		t.Errorf("unsafe cookie: %s", c)
	}
}

// TestLoginFlow registers, logs in, reads /me and logs out.
func TestLoginFlow(t *testing.T) {
	h, logs := newHandler(seededRepo(), time.Second)
	cookie := loginCookie(t, h)
	assertProtected(t, cookie)
	if cookie.MaxAge <= 0 || cookie.Value == "" {
		t.Errorf("login cookie: %s", cookie)
	}

	me := send(h, "GET", "/me", "", cookie)
	assertStatus(t, me, http.StatusOK)
	if body := me.Body.String(); !strings.Contains(body, "somchai@example.com") || strings.Contains(body, "argon2") {
		t.Errorf("unexpected /me body: %s", body)
	}

	out := send(h, "DELETE", "/sessions/current", "", cookie)
	assertStatus(t, out, http.StatusNoContent)
	cleared := onlyCookie(t, out)
	assertProtected(t, cleared)
	if cleared.MaxAge >= 0 {
		t.Errorf("logout cookie does not delete: %s", cleared)
	}
	// The old cookie is dead on the server, not only forgotten by the browser.
	assertStatus(t, send(h, "GET", "/me", "", cookie), http.StatusUnauthorized)

	for _, secret := range []string{cookie.Value, "somchai@example.com", "correct horse"} {
		assertNotLogged(t, logs.String(), secret)
	}
}

// assertNotLogged fails t when logs contains secret.
func assertNotLogged(t *testing.T, logs, secret string) {
	t.Helper()
	if strings.Contains(logs, secret) {
		t.Errorf("the log contains %q", secret)
	}
}

// TestFailedLoginRevealsNothing compares an unknown email with a wrong password.
func TestFailedLoginRevealsNothing(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	loginCookie(t, h)

	for _, body := range []string{
		`{"email":"nobody@example.com","password":"correct horse battery staple"}`,
		`{"email":"somchai@example.com","password":"wrong password entirely"}`,
	} {
		rec := send(h, "POST", "/sessions", body, nil)
		assertStatus(t, rec, http.StatusUnauthorized)
		assertNoCookie(t, rec)
		assertDetail(t, rec, "wrong email or password")
	}
}

// assertNoCookie fails t when rec sets a cookie.
func assertNoCookie(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Set-Cookie"); got != "" {
		t.Errorf("Set-Cookie = %q, want none", got)
	}
}

// assertDetail fails t unless rec is a problem with the given detail.
func assertDetail(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := decode[problem](t, rec).Detail; got != want {
		t.Errorf("detail = %q, want %q", got, want)
	}
}

// TestCrossOriginRequestsAreRejected covers what a browser sends from another
// site, and a client that is not a browser.
func TestCrossOriginRequestsAreRejected(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	tests := []struct {
		name, header, value string
		want                int
	}{
		{"cross-site", "Sec-Fetch-Site", "cross-site", 403},
		{"sibling subdomain", "Sec-Fetch-Site", "same-site", 403},
		{"old browser, foreign origin", "Origin", "http://evil.example", 403},
		{"own page", "Sec-Fetch-Site", "same-origin", 204},
		{"not a browser", "User-Agent", "curl", 204},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest("DELETE", "/sessions/current", nil)
			req.Header.Set(tc.header, tc.value)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			assertStatus(t, rec, tc.want)
		})
	}
}
