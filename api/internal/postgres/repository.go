// Package postgres implements catalog.Repository on top of PostgreSQL using
// the pgx driver. Nothing outside this package (and main.go, which wires it
// up) knows that a database exists: Service and the HTTP handlers only see
// the catalog.Repository interface.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// Every statement is a constant with $1, $2 ... placeholders. Values are sent
// to the server separately from the SQL text, so they can never change the
// meaning of the statement. NEVER build SQL with fmt.Sprintf or + on user
// input: that is how SQL injection happens.
const (
	columns = `id, name, description, price_satang, stock`

	getSQL = `SELECT ` + columns + ` FROM products WHERE id = $1`

	// Keyset pagination: "id > $after" jumps straight to the right place in
	// the primary-key index (OFFSET would read and throw away every earlier
	// row). ORDER BY id is what makes the pages stable.
	//
	// Two statements instead of one with "$1 = '' OR name ILIKE $1": a single
	// statement with optional conditions can stop the planner from using the
	// trigram indexes once PostgreSQL switches to a generic plan.
	searchAllSQL = `SELECT ` + columns + ` FROM products
		WHERE id > $1 AND (NOT $2 OR stock > 0)
		ORDER BY id
		LIMIT $3`

	// ESCAPE '\' pairs with containsPattern in like.go. The parentheses around
	// the OR matter: without them AND would bind tighter and break the filter.
	searchSQL = `SELECT ` + columns + ` FROM products
		WHERE (name ILIKE $1 ESCAPE '\' OR description ILIKE $1 ESCAPE '\')
		  AND id > $2 AND (NOT $3 OR stock > 0)
		ORDER BY id
		LIMIT $4`

	// "Upsert": insert, or replace when the id already exists.
	// created_at is left alone; updated_at moves.
	saveSQL = `INSERT INTO products (id, name, description, price_satang, stock)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (id) DO UPDATE SET
			name         = EXCLUDED.name,
			description  = EXCLUDED.description,
			price_satang = EXCLUDED.price_satang,
			stock        = EXCLUDED.stock,
			updated_at   = now()`

	// The condition and the subtraction are one statement. The UPDATE locks the
	// row; a concurrent UPDATE of the same row waits, then re-checks the WHERE
	// against the new stock (READ COMMITTED), so stock cannot be sold twice.
	// ::bigint lets a huge qty mean "not enough" instead of failing to encode.
	reserveSQL = `UPDATE products
		SET stock = stock - $2::bigint, updated_at = now()
		WHERE id = $1 AND stock >= $2::bigint
		RETURNING ` + columns
)

// Repository stores products in PostgreSQL.
type Repository struct {
	pool *pgxpool.Pool
}

// Compile-time check, same idea as in memory.go.
var _ catalog.Repository = (*Repository)(nil)

// NewRepository takes an already opened pool. The caller owns the pool and
// closes it (see Open and main.go). It returns a Repository that uses pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Open creates a connection pool and fails fast if the database is unreachable.
//
// A pool keeps a limited number of connections open and lends them to
// concurrent requests. Every PostgreSQL connection is a separate server
// process, so the pool size must stay well below the server's max_connections.
//
// dsn is the connection string (it holds the password: never log it); ctx
// bounds the attempt and the ping has its own 5-second limit. It returns the
// pool, which the caller must Close, or an error.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("create connection pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("reach database: %w", err)
	}
	return pool, nil
}

// Get returns the product with the given id, catalog.ErrNotFound when there
// is none, or a wrapped driver or context error.
func (r *Repository) Get(ctx context.Context, id string) (catalog.Product, error) {
	p, err := scanProduct(r.pool.QueryRow(ctx, getSQL, id))
	// Translate the driver's "no rows" into OUR domain error. Callers
	// (Service, handlers) must not know about pgx.
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.Product{}, catalog.ErrNotFound
	}
	if err != nil {
		return catalog.Product{}, wrapErr(ctx, "get product", err)
	}
	return p, nil
}

// Search returns the products selected by p, ordered by ID and at most
// p.Limit of them. The slice is never nil. It returns an error when p.Limit is
// below 1, or a wrapped driver or context error.
func (r *Repository) Search(ctx context.Context, p catalog.SearchParams) ([]catalog.Product, error) {
	if p.Limit < 1 {
		return nil, fmt.Errorf("search products: limit must be at least 1, got %d", p.Limit)
	}
	var (
		rows pgx.Rows
		err  error
	)
	if q := strings.TrimSpace(p.Query); q == "" {
		rows, err = r.pool.Query(ctx, searchAllSQL, p.AfterID, p.InStockOnly, p.Limit)
	} else {
		rows, err = r.pool.Query(ctx, searchSQL, containsPattern(q), p.AfterID, p.InStockOnly, p.Limit)
	}
	if err != nil {
		return nil, wrapErr(ctx, "search products", err)
	}
	defer rows.Close() // returns the connection to the pool; forgetting it leaks connections

	result := []catalog.Product{} // not nil: JSON must say [] rather than null
	// The scan error sits in the loop condition: a bad row stops the loop
	// before the next Next(), without an if nested inside the loop.
	var scanErr error
	for scanErr == nil && rows.Next() {
		result, scanErr = appendRow(result, rows)
	}
	if scanErr != nil {
		return nil, wrapErr(ctx, "read product row", scanErr)
	}
	// Next() returns false both at the end AND on failure; only Err() tells which.
	if err := rows.Err(); err != nil {
		return nil, wrapErr(ctx, "search products", err)
	}
	return result, nil
}

// appendRow scans the current row of rows and returns result with that
// product appended, or result unchanged and the scan error.
func appendRow(result []catalog.Product, rows pgx.Rows) ([]catalog.Product, error) {
	p, err := scanProduct(rows)
	if err != nil {
		return result, err
	}
	return append(result, p), nil
}

// Save inserts p, or replaces the row with the same ID (upsert). It returns a
// wrapped driver or context error, or nil.
func (r *Repository) Save(ctx context.Context, p catalog.Product) error {
	_, err := r.pool.Exec(ctx, saveSQL, p.ID, p.Name, p.Description, int64(p.Price), p.Stock)
	if err != nil {
		return wrapErr(ctx, fmt.Sprintf("save product %q", p.ID), err)
	}
	return nil
}

// ReserveStock subtracts qty from the stock of product id in one UPDATE and
// returns the updated product. It returns an error for qty < 1,
// catalog.ErrNotFound, catalog.ErrInsufficientStock or a wrapped driver error,
// and then changes nothing.
func (r *Repository) ReserveStock(ctx context.Context, id string, qty int) (catalog.Product, error) {
	if qty < 1 {
		return catalog.Product{}, fmt.Errorf("reserve stock: qty must be at least 1, got %d", qty)
	}
	p, err := scanProduct(r.pool.QueryRow(ctx, reserveSQL, id, qty))
	if err == nil {
		return p, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return catalog.Product{}, wrapErr(ctx, "reserve stock", err)
	}
	// No row was updated: either the product does not exist or it has too few.
	// This second query only picks the error message; nothing depends on it
	// for correctness.
	if _, err := r.Get(ctx, id); err != nil {
		return catalog.Product{}, err
	}
	return catalog.Product{}, catalog.ErrInsufficientStock
}

// scanner is satisfied by both a single row (QueryRow) and a result set (Query).
type scanner interface {
	Scan(dest ...any) error
}

// scanProduct reads the columns listed in `columns` from row. It returns the
// product, or the driver's error unchanged (pgx.ErrNoRows included) so the
// caller can decide what it means.
func scanProduct(row scanner) (catalog.Product, error) {
	var (
		p     catalog.Product
		price int64 // scan into a plain int64, then convert to the domain type
	)
	if err := row.Scan(&p.ID, &p.Name, &p.Description, &price, &p.Stock); err != nil {
		return catalog.Product{}, err
	}
	p.Price = catalog.Money(price)
	return p, nil
}

// wrapErr adds context to a driver error. If the request's context has
// already finished, THAT is the real cause, so it is reported (wrapped with
// %w) and errors.Is(err, context.DeadlineExceeded / context.Canceled) works
// for the HTTP layer regardless of how the driver words its own error.
//
// The driver error itself is wrapped too and may contain row values or
// connection details: it belongs in logs only, never in an HTTP response
// (httpapi.writeError already guarantees that for unknown errors).
//
// op names the failed operation for the log. It returns the wrapped error;
// it never returns nil.
func wrapErr(ctx context.Context, op string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", op, ctxErr)
	}
	return fmt.Errorf("%s: %w", op, err)
}

// ReserveMany reserves every item in one transaction, or none of them. It
// returns an error for a qty below 1, catalog.ErrNotFound,
// catalog.ErrInsufficientStock or a wrapped driver error, and then the
// transaction is rolled back; nil means every item was reserved.
func (r *Repository) ReserveMany(ctx context.Context, items []catalog.Reservation) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return wrapErr(ctx, "begin reservation", err)
	}
	// Covers every early return below. After a successful Commit it does nothing.
	defer func() { _ = tx.Rollback(ctx) }()

	// Every transaction locks rows in the same order (by id), so two carts can
	// never each hold a row the other is waiting for. Clone: do not reorder the
	// caller's slice.
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b catalog.Reservation) int { return strings.Compare(a.ID, b.ID) })

	// The error check sits in the loop condition, so the first failing item
	// stops the loop without an if nested inside it.
	for i := 0; err == nil && i < len(sorted); i++ {
		err = reserveInTx(ctx, tx, sorted[i])
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return wrapErr(ctx, "commit reservation", err)
	}
	return nil
}

// reserveInTx subtracts it.Qty from one product inside tx. It returns an
// error for a qty below 1, catalog.ErrNotFound, catalog.ErrInsufficientStock
// or a wrapped driver error; the caller then rolls tx back.
func reserveInTx(ctx context.Context, tx pgx.Tx, it catalog.Reservation) error {
	if it.Qty < 1 {
		return fmt.Errorf("reserve many: qty must be at least 1, got %d", it.Qty)
	}
	// tx, not r.pool: a pool query runs on another connection, outside the
	// transaction, and would be committed on its own.
	_, err := scanProduct(tx.QueryRow(ctx, reserveSQL, it.ID, it.Qty))
	if errors.Is(err, pgx.ErrNoRows) {
		return whyNotReserved(ctx, tx, it.ID)
	}
	if err != nil {
		return wrapErr(ctx, "reserve many", err)
	}
	return nil
}

// whyNotReserved is called after the reserve UPDATE matched no row. It looks
// product id up inside tx and returns catalog.ErrNotFound when it does not
// exist, catalog.ErrInsufficientStock when it does, or a wrapped driver error.
func whyNotReserved(ctx context.Context, tx pgx.Tx, id string) error {
	// Same connection again: asking the pool for a second one while
	// holding the first can exhaust the pool under load.
	_, err := scanProduct(tx.QueryRow(ctx, getSQL, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.ErrNotFound
	}
	if err != nil {
		return wrapErr(ctx, "reserve many", err)
	}
	return catalog.ErrInsufficientStock
}
