// Package postgres implements catalog.Repository on top of PostgreSQL using
// the pgx driver. Nothing outside this package (and main.go, which wires it
// up) knows that a database exists: Service and the HTTP handlers only see
// the catalog.Repository interface.
package postgres

import (
	"context"
	"errors"
	"fmt"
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
)

// Repository stores products in PostgreSQL.
type Repository struct {
	pool *pgxpool.Pool
}

// Compile-time check, same idea as in memory.go.
var _ catalog.Repository = (*Repository)(nil)

// NewRepository takes an already opened pool. The caller owns the pool and
// closes it (see Open and main.go).
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

// Open creates a connection pool and fails fast if the database is unreachable.
//
// A pool keeps a limited number of connections open and lends them to
// concurrent requests. Every PostgreSQL connection is a separate server
// process, so the pool size must stay well below the server's max_connections.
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

func (r *Repository) Get(ctx context.Context, id string) (catalog.Product, error) {
	p, err := scanProduct(r.pool.QueryRow(ctx, getSQL, id))
	if err != nil {
		// Translate the driver's "no rows" into OUR domain error. Callers
		// (Service, handlers) must not know about pgx.
		if errors.Is(err, pgx.ErrNoRows) {
			return catalog.Product{}, catalog.ErrNotFound
		}
		return catalog.Product{}, wrapErr(ctx, "get product", err)
	}
	return p, nil
}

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
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, wrapErr(ctx, "read product row", err)
		}
		result = append(result, p)
	}
	// Next() returns false both at the end AND on failure; only Err() tells which.
	if err := rows.Err(); err != nil {
		return nil, wrapErr(ctx, "search products", err)
	}
	return result, nil
}

func (r *Repository) Save(ctx context.Context, p catalog.Product) error {
	_, err := r.pool.Exec(ctx, saveSQL, p.ID, p.Name, p.Description, int64(p.Price), p.Stock)
	if err != nil {
		return wrapErr(ctx, fmt.Sprintf("save product %q", p.ID), err)
	}
	return nil
}

// scanner is satisfied by both a single row (QueryRow) and a result set (Query).
type scanner interface {
	Scan(dest ...any) error
}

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
func wrapErr(ctx context.Context, op string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", op, ctxErr)
	}
	return fmt.Errorf("%s: %w", op, err)
}
