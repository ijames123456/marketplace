// Package httpapi is the REST adapter: it translates HTTP into calls on
// catalog.Service and translates the results (and errors) back into HTTP.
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

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

type handler struct {
	svc    *catalog.Service
	logger *slog.Logger
}

// NewHandler builds the routes and wraps them in middleware.
func NewHandler(svc *catalog.Service, logger *slog.Logger, requestTimeout time.Duration) http.Handler {
	h := &handler{svc: svc, logger: logger}

	// Go 1.22+ ServeMux understands methods and {wildcards} in patterns.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /products", h.listProducts)
	mux.HandleFunc("GET /products/{id}", h.getProduct)
	mux.HandleFunc("POST /products", h.createProduct)

	// First in the list = outermost. The ID must exist before the logger runs,
	// and the logger must sit outside recoverer so it also records panics as 500.
	return chain(withProblemFallback(mux),
		withRequestID,
		logging(logger),
		recoverer(logger),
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

func (h *handler) health(w http.ResponseWriter, r *http.Request) {
	h.writeJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *handler) listProducts(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query() // parses the query string; do it once, not per parameter

	inStockOnly := false
	if raw := params.Get("in_stock"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			// Malformed input (400): the request could not even be understood.
			// A well-formed value that breaks a business rule is 422 (see writeError).
			writeProblem(w, r, http.StatusBadRequest, `query parameter "in_stock" must be true or false`, nil)
			return
		}
		inStockOnly = v
	}

	limit := 0 // 0 = let the Service pick its default
	if raw := params.Get("limit"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, `query parameter "limit" must be an integer`, nil)
			return
		}
		if v < 1 {
			// 0 must not silently mean "default": reject it like any other bad value.
			h.writeError(w, r, &catalog.ValidationError{Fields: []catalog.FieldError{
				{Field: "limit", Message: fmt.Sprintf("must be between 1 and %d", catalog.MaxPageSize)}}})
			return
		}
		limit = v // the upper bound is checked by the Service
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
func (h *handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var ve *catalog.ValidationError
	switch {
	case errors.As(err, &ve):
		fields := make([]fieldProblem, len(ve.Fields))
		for i, f := range ve.Fields {
			name := f.Field
			if pub, ok := publicFieldName[name]; ok {
				name = pub
			}
			fields[i] = fieldProblem{Field: name, Message: f.Message}
		}
		writeProblem(w, r, http.StatusUnprocessableEntity, "the request is well-formed but breaks validation rules", fields)

	case errors.Is(err, catalog.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "product not found", nil)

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

// writeJSON encodes BEFORE touching the ResponseWriter. Once WriteHeader runs
// the status line is gone for good, so an encoding failure afterwards could not
// be turned into a 500 any more.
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
