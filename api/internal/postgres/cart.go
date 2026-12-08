package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ijames123456/marketplace/api/internal/cart"
	"github.com/ijames123456/marketplace/api/internal/catalog"
)

const (
	cartItemsSQL = `SELECT product_id, quantity FROM cart_items WHERE user_id = $1 ORDER BY line_no`
	// One statement: with SELECT then INSERT, two first adds would both insert
	// and one would fail on the primary key.
	setCartItemSQL = `INSERT INTO cart_items (user_id, product_id, quantity) VALUES ($1, $2, $3)
		ON CONFLICT (user_id, product_id) DO UPDATE SET quantity = EXCLUDED.quantity`
	// Locks the owner's row so that changes to one cart wait for each other. NO
	// KEY UPDATE does not block rows that only refer to the user, like sessions.
	lockCartOwnerSQL = `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`
	// Leaves out the product being set: changing a line never needs a free slot.
	countOtherLinesSQL = `SELECT count(*) FROM cart_items WHERE user_id = $1 AND product_id <> $2`
	removeCartItemSQL  = `DELETE FROM cart_items WHERE user_id = $1 AND product_id = $2`
)

// CartRepository stores carts in PostgreSQL.
type CartRepository struct {
	pool *pgxpool.Pool
}

// Compile-time check that the interface is satisfied.
var _ cart.Repository = (*CartRepository)(nil)

// NewCartRepository returns a repository that uses pool. The caller owns and
// closes the pool.
func NewCartRepository(pool *pgxpool.Pool) *CartRepository {
	return &CartRepository{pool: pool}
}

// Items returns the user's lines in the order they were added (never nil), or a
// wrapped driver or context error.
func (r *CartRepository) Items(ctx context.Context, userID string) ([]cart.Item, error) {
	rows, err := r.pool.Query(ctx, cartItemsSQL, userID)
	if err != nil {
		return nil, wrapErr(ctx, "read cart", err)
	}
	// CollectRows closes rows, checks rows.Err and returns an empty, non-nil slice.
	items, err := pgx.CollectRows(rows, scanCartItem)
	if err != nil {
		return nil, wrapErr(ctx, "read cart", err)
	}
	return items, nil
}

// scanCartItem reads one cart line from row, or returns the driver's error.
func scanCartItem(row pgx.CollectableRow) (cart.Item, error) {
	var it cart.Item
	err := row.Scan(&it.ProductID, &it.Quantity)
	return it, err
}

// SetItem adds or replaces one line. It returns cart.ErrCartFull for a new line
// in a full cart, catalog.ErrNotFound when the product does not exist, a wrapped
// driver or context error, or nil.
func (r *CartRepository) SetItem(ctx context.Context, userID string, item cart.Item) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return wrapErr(ctx, "begin cart change", err)
	}
	// After a successful Commit, Rollback does nothing.
	defer func() { _ = tx.Rollback(ctx) }()
	if err := checkRoom(ctx, tx, userID, item.ProductID); err != nil {
		return err
	}
	if err := upsertCartItem(ctx, tx, userID, item); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrapErr(ctx, "commit cart change", err)
	}
	return nil
}

// checkRoom locks the cart of userID until tx ends, then returns
// cart.ErrCartFull if it has no room for productID, a wrapped driver or context
// error, or nil.
func checkRoom(ctx context.Context, tx pgx.Tx, userID, productID string) error {
	if _, err := tx.Exec(ctx, lockCartOwnerSQL, userID); err != nil {
		return wrapErr(ctx, "lock cart", err)
	}
	// A separate statement after the lock: under READ COMMITTED it sees what the
	// previous holder of the lock committed.
	var others int
	if err := tx.QueryRow(ctx, countOtherLinesSQL, userID, productID).Scan(&others); err != nil {
		return wrapErr(ctx, "count cart lines", err)
	}
	if others >= cart.MaxLines {
		return cart.ErrCartFull
	}
	return nil
}

// upsertCartItem writes item in the cart of userID through tx. It returns
// catalog.ErrNotFound, a wrapped driver or context error, or nil.
func upsertCartItem(ctx context.Context, tx pgx.Tx, userID string, item cart.Item) error {
	_, err := tx.Exec(ctx, setCartItemSQL, userID, item.ProductID, item.Quantity)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && pgErr.ConstraintName == "cart_items_product_fkey" {
		return catalog.ErrNotFound
	}
	if err != nil {
		return wrapErr(ctx, "set cart item", err)
	}
	return nil
}

// RemoveItem deletes one line if it is there. It returns a wrapped driver or
// context error, or nil.
func (r *CartRepository) RemoveItem(ctx context.Context, userID, productID string) error {
	if _, err := r.pool.Exec(ctx, removeCartItemSQL, userID, productID); err != nil {
		return wrapErr(ctx, "remove cart item", err)
	}
	return nil
}
