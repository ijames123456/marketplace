// Package carts serves the /cart routes.
package carts

import (
	"context"
	"net/http"

	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/httpapi/httpx"
)

// Handler serves the cart routes.
type Handler struct {
	svc    *cart.Service
	rsp    httpx.Responder
	userID func(context.Context) string
}

// New returns a Handler that runs the use cases of svc and answers through rsp.
// userID returns the ID of the logged-in caller; it is passed in so that this
// package does not have to import the accounts package.
func New(svc *cart.Service, rsp httpx.Responder, userID func(context.Context) string) *Handler {
	return &Handler{svc: svc, rsp: rsp, userID: userID}
}

// Routes adds the cart routes to mux. Every one is wrapped in requireUser: the
// owner of the cart comes ONLY from the session. No URL or body carries a user
// ID, so there is nothing a caller could change to reach another user's cart.
// It returns nothing.
func (h *Handler) Routes(mux *http.ServeMux, requireUser func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /cart", requireUser(h.view))
	mux.HandleFunc("PUT /cart/items/{product_id}", requireUser(h.setItem))
	mux.HandleFunc("DELETE /cart/items/{product_id}", requireUser(h.removeItem))
}

// Line is one line of the cart as clients see it.
type Line struct {
	Product        httpx.Product `json:"product"`
	Quantity       int           `json:"quantity"`
	SubtotalSatang int64         `json:"subtotal_satang"`
}

// Cart is the body of every cart response.
type Cart struct {
	Items       []Line `json:"items"`
	TotalSatang int64  `json:"total_satang"`
}

// toDTO returns the public form of c. Items is never null.
func toDTO(c cart.Cart) Cart {
	items := make([]Line, 0, len(c.Lines))
	for _, l := range c.Lines {
		items = append(items, Line{Product: httpx.ToProduct(l.Product), Quantity: l.Quantity, SubtotalSatang: int64(l.Subtotal())})
	}
	return Cart{Items: items, TotalSatang: int64(c.Total())}
}

// setQuantityRequest is the JSON body of PUT /cart/items/{product_id}.
type setQuantityRequest struct {
	Quantity int `json:"quantity"`
}

// view answers GET /cart with the caller's cart, or a problem.
func (h *Handler) view(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.View(r.Context(), h.userID(r.Context()))
	h.write(w, r, c, err)
}

// setItem answers PUT /cart/items/{product_id} with the new cart, or a problem.
func (h *Handler) setItem(w http.ResponseWriter, r *http.Request) {
	var req setQuantityRequest
	if !h.rsp.ReadBody(w, r, &req) {
		return
	}
	c, err := h.svc.SetQuantity(r.Context(), h.userID(r.Context()), r.PathValue("product_id"), req.Quantity)
	h.write(w, r, c, err)
}

// removeItem answers DELETE /cart/items/{product_id} with the new cart, or a
// problem.
func (h *Handler) removeItem(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Remove(r.Context(), h.userID(r.Context()), r.PathValue("product_id"))
	h.write(w, r, c, err)
}

// write sends c with 200, or the problem for err.
func (h *Handler) write(w http.ResponseWriter, r *http.Request, c cart.Cart, err error) {
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	h.rsp.JSON(w, r, http.StatusOK, toDTO(c))
}
