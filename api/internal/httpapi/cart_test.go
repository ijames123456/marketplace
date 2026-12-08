package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
)

// userCookie registers email on h, logs in and returns the session cookie. It
// stops t when the login fails.
func userCookie(t *testing.T, h http.Handler, email string) *http.Cookie {
	t.Helper()
	body := `{"email":"` + email + `","password":"correct horse battery staple"}`
	send(h, http.MethodPost, "/users", body, nil)
	rec := send(h, http.MethodPost, "/sessions", body, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("login = %d: %s", rec.Code, rec.Body)
	}
	return rec.Result().Cookies()[0]
}

// assertCart fails t unless rec is 200 with exactly these product IDs and total.
func assertCart(t *testing.T, rec *httptest.ResponseRecorder, total int64, ids ...string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	c := decode[cartDTO](t, rec)
	got := make([]string, 0, len(c.Items))
	for _, l := range c.Items {
		got = append(got, l.Product.ID)
	}
	if strings.Join(got, ",") != strings.Join(ids, ",") || c.TotalSatang != total {
		t.Errorf("cart = %v total %d, want %v total %d", got, c.TotalSatang, ids, total)
	}
}

// TestCartsAreSeparate is the W3 checkpoint: after logging in, a user sees and
// changes only their own cart.
func TestCartsAreSeparate(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	alice := userCookie(t, h, "alice@example.com")
	bob := userCookie(t, h, "bob@example.com")

	assertCart(t, send(h, http.MethodPut, "/cart/items/p1", `{"quantity":2}`, alice), 378000, "p1")
	assertCart(t, send(h, http.MethodGet, "/cart", "", bob), 0)
	assertCart(t, send(h, http.MethodPut, "/cart/items/p3", `{"quantity":1}`, bob), 99000, "p3")
	assertCart(t, send(h, http.MethodDelete, "/cart/items/p1", "", bob), 99000, "p3")
	assertCart(t, send(h, http.MethodGet, "/cart", "", alice), 378000, "p1")
}

// TestCartNeedsLogin checks 401 on every cart route without a cookie.
func TestCartNeedsLogin(t *testing.T) {
	h, _ := newHandler(seededRepo(), time.Second)
	requests := [][2]string{
		{http.MethodGet, "/cart"},
		{http.MethodPut, "/cart/items/p1"},
		{http.MethodDelete, "/cart/items/p1"},
	}
	for _, r := range requests {
		assertStatus(t, send(h, r[0], r[1], "", nil), http.StatusUnauthorized)
	}
}

// fullCart is a cart store that has no room for any new line.
type fullCart struct{ cart.Repository }

// SetItem ignores its arguments and returns cart.ErrCartFull.
func (fullCart) SetItem(context.Context, string, cart.Item) error { return cart.ErrCartFull }

// TestCartFull checks the status and the detail the web UI matches.
func TestCartFull(t *testing.T) {
	h, _ := newHandlerWithCarts(seededRepo(), auth.NewMemoryRepository(), fullCart{cart.NewMemoryRepository()}, time.Second)
	alice := userCookie(t, h, "alice@example.com")

	rec := send(h, http.MethodPut, "/cart/items/p1", `{"quantity":1}`, alice)
	assertStatus(t, rec, http.StatusConflict)
	if !strings.Contains(rec.Body.String(), `"cart is full"`) {
		t.Errorf("body = %s, want the detail \"cart is full\"", rec.Body)
	}
}
