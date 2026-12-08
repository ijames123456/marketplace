package httpapi

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// ---- JSON shapes (the public contract) --------------------------------------

// productDTO is what clients see. It is NOT catalog.Product: the domain type
// can change without breaking the API, and the unit is spelled out in the
// field name so humans and AI agents cannot mistake satang for baht.
type productDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	PriceSatang int64  `json:"price_satang"`
	Stock       int    `json:"stock"`
	InStock     bool   `json:"in_stock"`
}

// toDTO converts the domain product p into its public JSON shape.
func toDTO(p catalog.Product) productDTO {
	return productDTO{
		ID:          p.ID,
		Name:        p.Name,
		Description: p.Description,
		PriceSatang: int64(p.Price),
		Stock:       p.Stock,
		InStock:     p.InStock(),
	}
}

// listResponse wraps the array in an object so pagination fields can sit
// beside it. next_cursor is null on the last page.
type listResponse struct {
	Items      []productDTO `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}

// ---- handlers ---------------------------------------------------------------

// listProducts answers GET /products?q=&in_stock=&limit=&cursor= with one
// page of products, or a problem response. It writes to w and returns nothing.
func (h *handler) listProducts(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query() // parses the query string; do it once, not per parameter

	inStockOnly, ok := parseInStock(w, r, params.Get("in_stock"))
	if !ok {
		return
	}
	limit, ok := h.parseLimit(w, r, params.Get("limit"))
	if !ok {
		return
	}

	after, err := decodeCursor(params.Get("cursor"))
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, `query parameter "cursor" is not valid: use the next_cursor value of a previous response`, nil)
		return
	}

	page, err := h.svc.SearchProducts(r.Context(), catalog.SearchInput{
		Query:       params.Get("q"),
		InStockOnly: inStockOnly,
		After:       after,
		Limit:       limit,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	items := make([]productDTO, 0, len(page.Items)) // never nil -> JSON [] not null
	for _, p := range page.Items {
		items = append(items, toDTO(p))
	}
	resp := listResponse{Items: items}
	if c := encodeCursor(page.NextAfter); c != "" {
		resp.NextCursor = &c
	}
	h.writeJSON(w, r, http.StatusOK, resp)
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
		// A well-formed value that breaks a business rule is 422 (see writeError).
		writeProblem(w, r, http.StatusBadRequest, `query parameter "in_stock" must be true or false`, nil)
		return false, false
	}
	return v, true
}

// parseLimit reads the raw limit query parameter. It returns the limit (0 when
// raw is empty = let the Service pick its default) and true. On bad input it
// writes the problem to w (400 for a non-integer, 422 for a value below 1)
// and returns false as its second result; the caller must then stop.
func (h *handler) parseLimit(w http.ResponseWriter, r *http.Request, raw string) (int, bool) {
	if raw == "" {
		return 0, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		writeProblem(w, r, http.StatusBadRequest, `query parameter "limit" must be an integer`, nil)
		return 0, false
	}
	if v < 1 {
		// 0 must not silently mean "default": reject it like any other bad value.
		h.writeError(w, r, &catalog.ValidationError{Fields: []catalog.FieldError{
			{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", catalog.MaxPageSize)}}})
		return 0, false
	}
	return v, true // the upper bound is checked by the Service
}

// getProduct answers GET /products/{id} with the product, or a problem
// response. It writes to w and returns nothing.
func (h *handler) getProduct(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.GetProduct(r.Context(), r.PathValue("id"))
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	h.writeJSON(w, r, http.StatusOK, toDTO(p))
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
func (h *handler) createProduct(w http.ResponseWriter, r *http.Request) {
	var req createProductRequest
	if !h.readBody(w, r, &req) {
		return
	}

	p, err := h.svc.AddProduct(r.Context(), catalog.NewProduct{
		Name:        req.Name,
		Description: req.Description,
		Price:       catalog.Money(req.PriceSatang),
		Stock:       req.Stock,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	// 201 Created + Location tells the client where the new resource lives.
	w.Header().Set("Location", "/products/"+p.ID)
	h.writeJSON(w, r, http.StatusCreated, toDTO(p))
}
