package mcpapi

import (
	"context"
	"log/slog"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/cursor"
)

// callTimeout bounds one tool call, like the REST handler timeout.
const callTimeout = 5 * time.Second

// tools holds what the tool handlers need.
type tools struct {
	svc    *catalog.Service
	cart   *cart.Service
	logger *slog.Logger
}

// searchArgs is the input of search_products. The SDK infers the JSON Schema
// from these tags and rejects input that does not match it before our code
// runs. Business limits (query length, page size, price range) are NOT
// repeated here: the Service owns them.
type searchArgs struct {
	Query          string `json:"query,omitempty" jsonschema:"words to look for in the product name or description"`
	InStockOnly    bool   `json:"in_stock_only,omitempty" jsonschema:"only products that are in stock"`
	MinPriceSatang int64  `json:"min_price_satang,omitempty" jsonschema:"lowest price in satang, inclusive; omit for no minimum"`
	MaxPriceSatang int64  `json:"max_price_satang,omitempty" jsonschema:"highest price in satang, inclusive; omit for no maximum"`
	Limit          int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; default 20"`
	Cursor         string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous result, to get the next page"`
}

// inStockArgs is the input of list_in_stock_products: only the paging part of
// searchArgs, because the tool fixes everything else.
type inStockArgs struct {
	Limit  int    `json:"limit,omitempty" jsonschema:"page size, 1 to 100; default 20"`
	Cursor string `json:"cursor,omitempty" jsonschema:"next_cursor of a previous result, to get the next page"`
}

// getArgs is the input of get_product.
type getArgs struct {
	ID string `json:"id" jsonschema:"product ID, for example p_5bdaf80c6c1b4c677871ef3790c63122"`
}

// productOut is one product as a tool returns it. There is no description
// field on purpose: free text written by sellers is the easiest place to hide
// an instruction for the model (prompt injection).
type productOut struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	PriceSatang int64  `json:"price_satang"`
	Stock       int    `json:"stock"`
	InStock     bool   `json:"in_stock"`
}

// searchOut is the output of search_products.
type searchOut struct {
	Items      []productOut `json:"items"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

// register adds the catalog tools and the cart tools to srv. Read tools carry
// ReadOnlyHint; that is a hint for clients, NOT a permission: what a token may
// do is decided by requireScope inside each handler. OpenWorldHint is false
// because the marketplace is a closed domain (an unset hint means "true").
func (t *tools) register(srv *mcp.Server) {
	closedWorld := false
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld}
	t.registerCart(srv, closedWorld)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "search_products",
		Description: "Search the catalog by words and filters. Returns one page, ordered by ID, and next_cursor when more exist.",
		Annotations: readOnly,
	}, t.search)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "list_in_stock_products",
		Description: "List products that can be bought now (stock above zero). Same paging as search_products.",
		Annotations: readOnly,
	}, t.listInStock)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "get_product",
		Description: "Get one product by its ID.",
		Annotations: readOnly,
	}, t.get)
}

// search handles search_products. ctx is the call context; in is the
// validated input. It returns the page, or a tool error (see toolError).
func (t *tools) search(ctx context.Context, req *mcp.CallToolRequest, in searchArgs) (_ *mcp.CallToolResult, _ searchOut, err error) {
	defer recoverTool(t.logger, "search_products", &err)
	if _, err := requireScope(req, auth.ScopeProductsRead); err != nil {
		return nil, searchOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	after, err := cursor.Decode(in.Cursor)
	if err != nil {
		return nil, searchOut{}, toolError(t.logger, "search_products", err)
	}
	page, err := t.svc.SearchProducts(ctx, catalog.SearchInput{
		Query:       in.Query,
		InStockOnly: in.InStockOnly,
		MinPrice:    catalog.Money(in.MinPriceSatang),
		MaxPrice:    catalog.Money(in.MaxPriceSatang),
		After:       after,
		Limit:       in.Limit,
	})
	if err != nil {
		return nil, searchOut{}, toolError(t.logger, "search_products", err)
	}
	out := searchOut{Items: make([]productOut, 0, len(page.Items)), NextCursor: cursor.Encode(page.NextAfter)}
	for _, p := range page.Items {
		out.Items = append(out.Items, toProductOut(p))
	}
	return nil, out, nil
}

// listInStock handles list_in_stock_products. It is search with one filter
// fixed, so it calls search instead of the Service twice: no rule is copied,
// and a fix to search is a fix here. ctx, req and in are as in search.
func (t *tools) listInStock(ctx context.Context, req *mcp.CallToolRequest, in inStockArgs) (*mcp.CallToolResult, searchOut, error) {
	return t.search(ctx, req, searchArgs{InStockOnly: true, Limit: in.Limit, Cursor: in.Cursor})
}

// get handles get_product. ctx is the call context; in carries the ID. It
// returns the product, or a tool error (see toolError).
func (t *tools) get(ctx context.Context, req *mcp.CallToolRequest, in getArgs) (_ *mcp.CallToolResult, _ productOut, err error) {
	defer recoverTool(t.logger, "get_product", &err)
	if _, err := requireScope(req, auth.ScopeProductsRead); err != nil {
		return nil, productOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	p, err := t.svc.GetProduct(ctx, in.ID)
	if err != nil {
		return nil, productOut{}, toolError(t.logger, "get_product", err)
	}
	return nil, toProductOut(p), nil
}

// toProductOut converts the domain product p to its tool shape.
func toProductOut(p catalog.Product) productOut {
	return productOut{ID: p.ID, Name: p.Name, PriceSatang: int64(p.Price), Stock: p.Stock, InStock: p.InStock()}
}
