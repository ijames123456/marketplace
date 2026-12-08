// Package postgres implements catalog.Repository and auth.Repository on top of
// PostgreSQL using the pgx driver. Nothing outside this package (and main.go,
// which wires it up) knows that a database exists: the Services and the HTTP
// handlers only see those interfaces.
package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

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

// wrapErr adds context to a driver error. If the request's context has
// already finished, THAT is the real cause, so it is reported (wrapped with
// %w) and errors.Is(err, context.DeadlineExceeded / context.Canceled) works
// for the HTTP layer regardless of how the driver words its own error.
//
// The driver error itself is wrapped too and may contain row values or
// connection details: it belongs in logs only, never in an HTTP response
// (httpx.Responder.Error already guarantees that for unknown errors).
//
// op names the failed operation for the log. It returns the wrapped error;
// it never returns nil.
func wrapErr(ctx context.Context, op string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%s: %w", op, ctxErr)
	}
	return fmt.Errorf("%s: %w", op, err)
}
