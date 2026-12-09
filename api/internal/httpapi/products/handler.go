// Package products serves the /products routes.
package products

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/cursor"
	"github.com/ijames123456/marketplace/api/internal/httpapi/httpx"
)

// Handler serves the product routes.
type Handler struct {
	svc    *catalog.Service
	rsp    httpx.Responder
	userID func(context.Context) string
}

// New returns a Handler that runs the use cases of svc and answers through rsp.
// userID returns the logged-in caller's ID; it is passed in so that this
// package does not import the accounts handlers.
func New(svc *catalog.Service, rsp httpx.Responder, userID func(context.Context) string) *Handler {
	return &Handler{svc: svc, rsp: rsp, userID: userID}
}

// Routes adds the product routes to mux. requireUser wraps the routes that
// need a logged-in caller. It returns nothing.
func (h *Handler) Routes(mux *http.ServeMux, requireUser func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /products", h.listProducts)
	mux.HandleFunc("GET /products/{id}", h.getProduct)
	mux.HandleFunc("POST /products", requireUser(h.createProduct))
}

// ---- JSON shapes (the public contract) --------------------------------------

// Product is the public shape of a product.
type Product = httpx.Product

// ListResponse wraps the array in an object so pagination fields can sit
// beside it. next_cursor is null on the last page.
type ListResponse struct {
	Items      []Product `json:"items"`
	NextCursor *string   `json:"next_cursor"`
}

// ---- handlers ---------------------------------------------------------------

// parseSearch reads q, in_stock, min_price_satang, max_price_satang, limit and
// cursor from r. It returns the search and true, or writes a problem response
// to w and returns false.
func (h *Handler) parseSearch(w http.ResponseWriter, r *http.Request) (catalog.SearchInput, bool) {
	params := r.URL.Query() // parses the query string; do it once, not per parameter
	none := catalog.SearchInput{}

	inStockOnly, ok := parseInStock(w, r, params.Get("in_stock"))
	if !ok {
		return none, false
	}
	minPrice, ok := h.parsePrice(w, r, "min_price", params.Get("min_price_satang"))
	if !ok {
		return none, false
	}
	maxPrice, ok := h.parsePrice(w, r, "max_price", params.Get("max_price_satang"))
	if !ok {
		return none, false
	}
	limit, ok := h.parseLimit(w, r, params.Get("limit"))
	if !ok {
		return none, false
	}
	after, err := cursor.Decode(params.Get("cursor"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, `query parameter "cursor" is not valid: use the next_cursor value of a previous response`, nil)
		return none, false
	}
	return catalog.SearchInput{
		Query:       params.Get("q"),
		InStockOnly: inStockOnly,
		MinPrice:    minPrice,
		MaxPrice:    maxPrice,
		After:       after,
		Limit:       limit,
	}, true
}

// parsePrice reads the price bound raw of the domain field named field. It
// returns the amount (0 when raw is empty) and true, or writes 400 (not an
// integer) or 422 (below 1) to w and returns false.
func (h *Handler) parsePrice(w http.ResponseWriter, r *http.Request, field, raw string) (catalog.Money, bool) {
	if raw == "" {
		return 0, true
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, fmt.Sprintf(`query parameter "%s_satang" must be an integer`, field), nil)
		return 0, false
	}
	if v < 1 {
		// 0 must not silently mean "no bound".
		h.rsp.Error(w, r, &catalog.ValidationError{Fields: []catalog.FieldError{
			{Field: field, Message: fmt.Sprintf("must be between 1 and %d", catalog.MaxPrice)}}})
		return 0, false
	}
	return catalog.Money(v), true // the upper bound is checked by the Service
}

// listProducts answers GET /products (see parseSearch for the parameters) with one
// page of products, or a problem response. It writes to w and returns nothing.
func (h *Handler) listProducts(w http.ResponseWriter, r *http.Request) {
	search, ok := h.parseSearch(w, r)
	if !ok {
		return
	}

	page, err := h.svc.SearchProducts(r.Context(), search)
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}

	items := make([]Product, 0, len(page.Items)) // never nil -> JSON [] not null
	for _, p := range page.Items {
		items = append(items, httpx.ToProduct(p))
	}
	resp := ListResponse{Items: items}
	if c := cursor.Encode(page.NextAfter); c != "" {
		resp.NextCursor = &c
	}
	h.rsp.JSON(w, r, http.StatusOK, resp)
}

// parseInStock reads the raw in_stock query parameter. It returns the filter
// value (false when raw is empty) and true, or writes a 400 problem to w and
// returns false as its second result; the caller must then stop.
func parseInStock(w http.ResponseWriter, r *http.Request, raw string) (bool, bool) {
	if raw == "" {
		return false, true
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		// Malformed input (400): the request could not even be understood.
		// A well-formed value that breaks a business rule is 422 (see httpx.Responder.Error).
		httpx.WriteProblem(w, r, http.StatusBadRequest, `query parameter "in_stock" must be true or false`, nil)
		return false, false
	}
	return v, true
}

// parseLimit reads the raw limit query parameter. It returns the limit (0 when
// raw is empty = let the Service pick its default) and true. On bad input it
// writes the problem to w (400 for a non-integer, 422 for a value below 1)
// and returns false as its second result; the caller must then stop.
func (h *Handler) parseLimit(w http.ResponseWriter, r *http.Request, raw string) (int, bool) {
	if raw == "" {
		return 0, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, `query parameter "limit" must be an integer`, nil)
		return 0, false
	}
	if v < 1 {
		// 0 must not silently mean "default": reject it like any other bad value.
		h.rsp.Error(w, r, &catalog.ValidationError{Fields: []catalog.FieldError{
			{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", catalog.MaxPageSize)}}})
		return 0, false
	}
	return v, true // the upper bound is checked by the Service
}

// getProduct answers GET /products/{id} with the product, or a problem
// response. It writes to w and returns nothing.
func (h *Handler) getProduct(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.GetProduct(r.Context(), r.PathValue("id"))
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}
	h.rsp.JSON(w, r, http.StatusOK, httpx.ToProduct(p))
}

// createProductRequest is the JSON body of POST /products. There is no id (the
// server assigns it) and no in_stock (derived from stock).
type createProductRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSatang int64  `json:"price_satang"`
	Stock       int    `json:"stock"` // optional: omitted means 0
}

// createProduct answers POST /products: 201 with the new product and a
// Location header, or a problem response. It writes to w and returns nothing.
func (h *Handler) createProduct(w http.ResponseWriter, r *http.Request) {
	var req createProductRequest
	if !h.rsp.ReadBody(w, r, &req) {
		return
	}

	p, replayed, err := h.addProduct(r, catalog.NewProduct{
		Name:        req.Name,
		Description: req.Description,
		Price:       catalog.Money(req.PriceSatang),
		Stock:       req.Stock,
	})
	if err != nil {
		h.rsp.Error(w, r, err)
		return
	}

	// A replay answers exactly like the first call (same body, same Location),
	// so a client that lost the first answer needs no special case.
	// The status and body stay the same, so a client can ignore this header. It
	// is there for logs and debugging.
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	// 201 Created + Location tells the client where the new resource lives.
	w.Header().Set("Location", "/products/"+p.ID)
	h.rsp.JSON(w, r, http.StatusCreated, httpx.ToProduct(p))
}

// addProduct creates the product of in, once per Idempotency-Key when r carries
// one. It returns the product and whether it is a replay, or
// catalog.ErrInvalidIdempotencyKey for more than one header, or the Service's
// error.
func (h *Handler) addProduct(r *http.Request, in catalog.NewProduct) (catalog.Product, bool, error) {
	// Values, not Get: Get cannot tell "no header" from an empty one, and would
	// silently pick the first of two.
	keys := r.Header.Values("Idempotency-Key")
	switch len(keys) {
	case 0: // optional: without a key every request creates a product
		p, err := h.svc.AddProduct(r.Context(), in)
		return p, false, err
	case 1:
		return h.svc.AddProductOnce(r.Context(), h.userID(r.Context()), keys[0], in)
	default:
		return catalog.Product{}, false, catalog.ErrInvalidIdempotencyKey
	}
}
