// Package httpapi is the REST adapter: it translates HTTP into calls on
// catalog.Service, auth.Service and cart.Service and translates the results (and errors) back into HTTP.
// It contains no business rules.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// handler holds what every HTTP handler method needs: the use cases and a
// logger.
type handler struct {
	svc    *catalog.Service
	auth   *auth.Service
	cart   *cart.Service
	logger *slog.Logger
}

// NewHandler builds the routes and wraps them in middleware.
// svc, authSvc and cartSvc run the use cases, logger receives access and error logs, and
// requestTimeout is the deadline given to every request, and opts add optional
// routes. It returns the complete http.Handler.
func NewHandler(svc *catalog.Service, authSvc *auth.Service, cartSvc *cart.Service, logger *slog.Logger, requestTimeout time.Duration, opts ...Option) http.Handler {
	h := &handler{svc: svc, auth: authSvc, cart: cartSvc, logger: logger}

	// Go 1.22+ ServeMux understands methods and {wildcards} in patterns.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /products", h.listProducts)
	mux.HandleFunc("GET /products/{id}", h.getProduct)
	mux.HandleFunc("POST /products", h.requireUser(h.createProduct))
	mux.HandleFunc("POST /users", h.register)
	mux.HandleFunc("POST /sessions", h.login)
	mux.HandleFunc("DELETE /sessions/current", h.logout)
	mux.HandleFunc("GET /me", h.requireUser(h.me))
	mux.HandleFunc("GET /cart", h.requireUser(h.viewCart))
	mux.HandleFunc("PUT /cart/items/{product_id}", h.requireUser(h.setCartItem))
	mux.HandleFunc("DELETE /cart/items/{product_id}", h.requireUser(h.removeCartItem))
	for _, opt := range opts {
		opt(mux)
	}

	// First in the list = outermost. The ID must exist before the logger runs,
	// and the logger must sit outside recoverer so it also records panics as 500.
	return chain(withProblemFallback(mux),
		withRequestID,
		logging(logger),
		recoverer(logger),
		crossOriginProtection(),
		withTimeout(requestTimeout),
	)
}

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

// health answers GET /healthz with 200 {"status":"ok"}. It writes to w and
// returns nothing.
func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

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
	if err := decodeJSON(w, r, &req); err != nil {
		var be *bodyError
		errors.As(err, &be)
		writeProblem(w, r, be.status, be.msg, nil)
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

// publicFieldName maps domain field names to the names clients actually send.
var publicFieldName = map[string]string{"price": "price_satang"}

// ---- error -> HTTP mapping --------------------------------------------------

// writeError is the ONE place where domain errors become HTTP responses.
// The order of the cases matters: most specific first.
//
// r supplies the context and request ID; err is the error from the Service.
// It writes the response to w (nothing for a cancelled client) and returns
// nothing.
func (h *handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *catalog.ValidationError
	var ave *auth.ValidationError
	switch {
	case errors.As(err, &ve):
		writeProblem(w, r, http.StatusUnprocessableEntity, "the request is well-formed but breaks validation rules", toFieldProblems(ve.Fields))

	case errors.As(err, &ave):
		writeProblem(w, r, http.StatusUnprocessableEntity, "the request is well-formed but breaks validation rules", toAuthFieldProblems(ave.Fields))

	case errors.Is(err, auth.ErrEmailTaken):
		writeProblem(w, r, http.StatusConflict, "this email is already registered", nil)

	case errors.Is(err, auth.ErrInvalidCredentials):
		writeProblem(w, r, http.StatusUnauthorized, "wrong email or password", nil)

	case errors.Is(err, auth.ErrUnauthenticated):
		writeProblem(w, r, http.StatusUnauthorized, "log in first", nil)

	case errors.Is(err, catalog.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "product not found", nil)

	case errors.Is(err, catalog.ErrInsufficientStock):
		// The web UI matches this text: 409 can mean more than one thing.
		writeProblem(w, r, http.StatusConflict, "not enough stock", nil)

	case errors.Is(err, cart.ErrCartFull):
		writeProblem(w, r, http.StatusConflict, "cart is full", nil)

	case errors.Is(err, context.DeadlineExceeded):
		h.logger.LogAttrs(r.Context(), slog.LevelWarn, "request timed out",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		writeProblem(w, r, http.StatusServiceUnavailable, "the server could not answer in time, please retry", nil)

	case errors.Is(err, context.Canceled):
		// The client hung up. Nobody is listening, so write nothing.
		h.logger.LogAttrs(r.Context(), slog.LevelInfo, "client cancelled request",
			slog.String("request_id", RequestID(r.Context())))

	default:
		// Unknown failure: the full error goes to the log, the client gets a
		// generic message. Internal text (SQL, hostnames, file paths) must never leak.
		h.logger.LogAttrs(r.Context(), slog.LevelError, "unhandled error",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		writeProblem(w, r, http.StatusInternalServerError, "internal server error", nil)
	}
}

// toFieldProblems converts domain field errors into the public "errors"
// entries, renaming fields to what clients send. It returns a slice of the
// same length and order.
func toFieldProblems(fields []catalog.FieldError) []fieldProblem {
	out := make([]fieldProblem, len(fields))
	for i, f := range fields {
		out[i] = fieldProblem{Field: publicName(f.Field), Message: f.Message}
	}
	return out
}

// toAuthFieldProblems is toFieldProblems for auth errors, whose field names
// are already the public ones. It returns a slice of the same length and order.
func toAuthFieldProblems(fields []auth.FieldError) []fieldProblem {
	out := make([]fieldProblem, len(fields))
	for i, f := range fields {
		out[i] = fieldProblem{Field: f.Field, Message: f.Message}
	}
	return out
}

// publicName returns the client-facing name of a domain field, or the field
// itself when both names are the same.
func publicName(field string) string {
	if pub, ok := publicFieldName[field]; ok {
		return pub
	}
	return field
}

// writeJSON encodes BEFORE touching the ResponseWriter. Once WriteHeader runs
// the status line is gone for good, so an encoding failure afterwards could not
// be turned into a 500 any more.
//
// r supplies the context for logging; status is sent on success; v is the
// value to encode. It returns nothing: the response is written to w.
func (h *handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		h.logger.LogAttrs(r.Context(), slog.LevelError, "encode response",
			slog.String("error", err.Error()), slog.String("request_id", RequestID(r.Context())))
		writeProblem(w, r, http.StatusInternalServerError, "internal server error", nil)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}
