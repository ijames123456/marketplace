package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// keyboard is a valid body for POST /products.
const keyboard = `{"name":"Keyboard","price_satang":100}`

// postKeys sends POST /products with body to h, with one Idempotency-Key header
// per entry of keys, and returns the recorded response.
func postKeys(h http.Handler, body string, keys ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/products", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for _, k := range keys {
		req.Header.Add("Idempotency-Key", k)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// assertReplayed reports through t unless rec's Idempotent-Replayed is want.
func assertReplayed(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := rec.Header().Get("Idempotent-Replayed"); got != want {
		t.Errorf("Idempotent-Replayed = %q, want %q", got, want)
	}
}

// TestCreateWithoutKeyIsNeverReplayed checks that a request without a key
// carries no replay header, even when repeated.
func TestCreateWithoutKeyIsNeverReplayed(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	assertReplayed(t, postKeys(h, keyboard), "")
	assertReplayed(t, postKeys(h, keyboard), "")
}

// TestIdempotentCreate checks that a repeat gets the first answer, even when
// its JSON is written differently, and that other values are refused.
func TestIdempotentCreate(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)

	first := postKeys(h, keyboard, "k1")
	assertStatus(t, first, http.StatusCreated)
	again := postKeys(h, `{ "price_satang": 100, "stock": 0, "name": " Keyboard " }`, "k1")
	assertStatus(t, again, http.StatusCreated)
	assertReplayed(t, first, "")
	assertReplayed(t, again, "true")
	if again.Body.String() != first.Body.String() || again.Header().Get("Location") != first.Header().Get("Location") {
		t.Errorf("replay = %s %s, want %s %s", again.Header().Get("Location"), again.Body,
			first.Header().Get("Location"), first.Body)
	}
	assertStatus(t, postKeys(h, `{"name":"Mouse","price_satang":100}`, "k1"), http.StatusUnprocessableEntity)
}

// TestIdempotencyKeyIsPerUser checks that two users with the same key get two
// products.
func TestIdempotencyKeyIsPerUser(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	somchai := loggedIn(t, h)
	other := `{"email":"malee@example.com","password":"correct horse battery staple"}`
	assertStatus(t, post(h, "/users", "application/json", other), http.StatusCreated)
	login := post(h, "/sessions", "application/json", other)
	assertStatus(t, login, http.StatusCreated)
	malee := withCookie(h, login.Result().Cookies()[0])

	a := decode[productDTO](t, postKeys(somchai, keyboard, "shared"))
	b := decode[productDTO](t, postKeys(malee, keyboard, "shared"))
	if a.ID == b.ID {
		t.Errorf("both users got product %q", a.ID)
	}
}

// TestIdempotencyKeyRules checks which header values are accepted.
func TestIdempotencyKeyRules(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	tests := []struct {
		name string
		keys []string
		want int
	}{
		{"no header", nil, 201},
		{"longest", []string{strings.Repeat("a", 255)}, 201},
		{"too long", []string{strings.Repeat("a", 256)}, 400},
		{"empty", []string{""}, 400},
		{"space", []string{"a b"}, 400},
		{"not ASCII", []string{"คีย์"}, 400},
		{"two headers", []string{"a", "b"}, 400},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { assertStatus(t, postKeys(h, keyboard, tc.keys...), tc.want) })
	}
}

// TestRejectedRequestKeepsKeyFree checks that a 422 does not use up the key.
func TestRejectedRequestKeepsKeyFree(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	h = loggedIn(t, h)
	assertStatus(t, postKeys(h, `{"name":"","price_satang":100}`, "k"), http.StatusUnprocessableEntity)
	assertStatus(t, postKeys(h, keyboard, "k"), http.StatusCreated)
}
