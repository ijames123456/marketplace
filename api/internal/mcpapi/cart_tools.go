package mcpapi

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ijames123456/marketplace/api/internal/auth"
	"github.com/ijames123456/marketplace/api/internal/cart"
)

// setQuantityArgs is the input of set_cart_quantity. There is no user ID and no
// cart ID: the cart is always the one of the token's owner, so the model has
// nothing to guess and nobody else's cart to ask for.
type setQuantityArgs struct {
	ProductID string `json:"product_id" jsonschema:"product ID, for example p_5bdaf80c6c1b4c677871ef3790c63122"`
	Quantity  int    `json:"quantity" jsonschema:"units to hold in the cart, 1 to 99; replaces the old quantity"`
}

// emptyArgs is the input of a tool that takes none.
type emptyArgs struct{}

// cartLineOut is one cart line as a tool returns it. Like productOut it has no
// description: seller-written text stays away from the model.
type cartLineOut struct {
	ProductID      string `json:"product_id"`
	Name           string `json:"name"`
	PriceSatang    int64  `json:"price_satang"`
	Quantity       int    `json:"quantity"`
	SubtotalSatang int64  `json:"subtotal_satang"`
}

// cartOut is the output of both cart tools.
type cartOut struct {
	Lines       []cartLineOut `json:"lines"`
	TotalSatang int64         `json:"total_satang"`
}

// registerCart adds the two cart tools to srv. closedWorld is false and is
// used as OpenWorldHint: the marketplace is a closed domain.
//
// set_cart_quantity replaces the quantity and never adds, so repeating it
// changes nothing more: it is IdempotentHint and needs no Idempotency-Key.
// DestructiveHint stays at its default (true) because it overwrites an old
// value.
func (t *tools) registerCart(srv *mcp.Server, closedWorld bool) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "view_cart",
		Description: "Show the cart of the person who issued your token, with current prices. Needs the cart:read scope.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closedWorld},
	}, t.viewCart)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "set_cart_quantity",
		Description: "Set how many units of a product the cart holds (1 to 99). It replaces the old quantity. Stock is checked but not reserved. Returns the whole cart. Needs the cart:write scope.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closedWorld},
	}, t.setQuantity)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "remove_from_cart",
		Description: "Take one product out of the cart. Succeeds also when it was not in the cart. Returns the whole cart. Needs the cart:write scope.",
		Annotations: &mcp.ToolAnnotations{IdempotentHint: true, OpenWorldHint: &closedWorld},
	}, t.removeFromCart)
}

// removeArgs is the input of remove_from_cart.
type removeArgs struct {
	ProductID string `json:"product_id" jsonschema:"product ID to take out of the cart"`
}

// removeFromCart handles remove_from_cart. ctx, req and in are as in
// setQuantity. It returns the whole new cart, or a tool error. A product that
// is not in the cart is not an error: cart.Service.Remove decides that, not
// this code.
func (t *tools) removeFromCart(ctx context.Context, req *mcp.CallToolRequest, in removeArgs) (_ *mcp.CallToolResult, _ cartOut, err error) {
	defer recoverTool(t.logger, "remove_from_cart", &err)
	userID, err := requireScope(req, auth.ScopeCartWrite)
	if err != nil {
		return nil, cartOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	c, err := t.cart.Remove(ctx, userID, in.ProductID)
	if err != nil {
		return nil, cartOut{}, toolError(t.logger, "remove_from_cart", err)
	}
	return nil, toCartOut(c), nil
}

// viewCart handles view_cart. ctx is the call context and req carries the
// token. It returns the cart, or a tool error (see toolError).
func (t *tools) viewCart(ctx context.Context, req *mcp.CallToolRequest, _ emptyArgs) (_ *mcp.CallToolResult, _ cartOut, err error) {
	defer recoverTool(t.logger, "view_cart", &err)
	userID, err := requireScope(req, auth.ScopeCartRead)
	if err != nil {
		return nil, cartOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	c, err := t.cart.View(ctx, userID)
	if err != nil {
		return nil, cartOut{}, toolError(t.logger, "view_cart", err)
	}
	return nil, toCartOut(c), nil
}

// setQuantity handles set_cart_quantity. ctx, req and in are as in viewCart
// and search. It returns the whole new cart, or a tool error.
func (t *tools) setQuantity(ctx context.Context, req *mcp.CallToolRequest, in setQuantityArgs) (_ *mcp.CallToolResult, _ cartOut, err error) {
	defer recoverTool(t.logger, "set_cart_quantity", &err)
	userID, err := requireScope(req, auth.ScopeCartWrite)
	if err != nil {
		return nil, cartOut{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()

	c, err := t.cart.SetQuantity(ctx, userID, in.ProductID, in.Quantity)
	if err != nil {
		return nil, cartOut{}, toolError(t.logger, "set_cart_quantity", err)
	}
	return nil, toCartOut(c), nil
}

// toCartOut converts the domain cart c to its tool shape.
func toCartOut(c cart.Cart) cartOut {
	out := cartOut{Lines: make([]cartLineOut, 0, len(c.Lines)), TotalSatang: int64(c.Total())}
	for _, l := range c.Lines {
		out.Lines = append(out.Lines, cartLineOut{
			ProductID: l.Product.ID, Name: l.Product.Name, PriceSatang: int64(l.Product.Price),
			Quantity: l.Quantity, SubtotalSatang: int64(l.Subtotal()),
		})
	}
	return out
}
