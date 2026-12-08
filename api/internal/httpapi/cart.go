package httpapi

import (
	"errors"
	"net/http"

	"github.com/ijames123456/marketplace/api/internal/cart"
)

// cartLineDTO is one line of the cart as clients see it.
type cartLineDTO struct {
	Product        productDTO `json:"product"`
	Quantity       int        `json:"quantity"`
	SubtotalSatang int64      `json:"subtotal_satang"`
}

// cartDTO is the body of every cart response.
type cartDTO struct {
	Items       []cartLineDTO `json:"items"`
	TotalSatang int64         `json:"total_satang"`
}

// toCartDTO returns the public form of c. Items is never null.
func toCartDTO(c cart.Cart) cartDTO {
	items := make([]cartLineDTO, 0, len(c.Lines))
	for _, l := range c.Lines {
		items = append(items, cartLineDTO{Product: toDTO(l.Product), Quantity: l.Quantity, SubtotalSatang: int64(l.Subtotal())})
	}
	return cartDTO{Items: items, TotalSatang: int64(c.Total())}
}

// setQuantityRequest is the JSON body of PUT /cart/items/{product_id}.
type setQuantityRequest struct {
	Quantity int `json:"quantity"`
}

// The three handlers below must be wrapped in requireUser. The owner of the
// cart comes ONLY from the session: no URL or body carries a user ID, so there
// is nothing a caller could change to reach another user's cart.

// viewCart answers GET /cart with the caller's cart, or a problem.
func (h *handler) viewCart(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	c, err := h.cart.View(r.Context(), u.ID)
	h.writeCart(w, r, c, err)
}

// setCartItem answers PUT /cart/items/{product_id} with the new cart, or a
// problem.
func (h *handler) setCartItem(w http.ResponseWriter, r *http.Request) {
	var req setQuantityRequest
	err := decodeJSON(w, r, &req)
	var be *bodyError
	if errors.As(err, &be) {
		writeProblem(w, r, be.status, be.msg, nil)
		return
	}
	u, _ := CurrentUser(r.Context())
	c, err := h.cart.SetQuantity(r.Context(), u.ID, r.PathValue("product_id"), req.Quantity)
	h.writeCart(w, r, c, err)
}

// removeCartItem answers DELETE /cart/items/{product_id} with the new cart, or
// a problem.
func (h *handler) removeCartItem(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r.Context())
	c, err := h.cart.Remove(r.Context(), u.ID, r.PathValue("product_id"))
	h.writeCart(w, r, c, err)
}

// writeCart sends c with 200, or the problem for err.
func (h *handler) writeCart(w http.ResponseWriter, r *http.Request, c cart.Cart, err error) {
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, http.StatusOK, toCartDTO(c))
}
