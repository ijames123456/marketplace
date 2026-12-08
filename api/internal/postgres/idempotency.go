package postgres

import (
	"bytes"
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

const (
	// Claim the key: insert it, or take over a row that has expired. A live row
	// is left alone and zero rows are affected. If another transaction has
	// inserted the same key and not finished, PostgreSQL makes this statement
	// WAIT for it: after its COMMIT we see a live row, after its ROLLBACK we
	// insert. No "in progress" state has to be stored or cleaned up.
	claimKeySQL = `INSERT INTO idempotency_keys AS k
			(user_id, key, fingerprint, product_id, name, description, price_satang, stock, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (user_id, key) DO UPDATE SET
			fingerprint  = EXCLUDED.fingerprint,
			product_id   = EXCLUDED.product_id,
			name         = EXCLUDED.name,
			description  = EXCLUDED.description,
			price_satang = EXCLUDED.price_satang,
			stock        = EXCLUDED.stock,
			expires_at   = EXCLUDED.expires_at
		WHERE k.expires_at <= $10`

	replaySQL = `SELECT fingerprint, product_id, name, description, price_satang, stock
		FROM idempotency_keys WHERE user_id = $1 AND key = $2`
)

// CreateOnce stores p and the key k in one transaction, so both exist or
// neither does. When k is already live it stores nothing and returns the
// product saved with it. It returns catalog.ErrIdempotencyKeyReused when that
// key has another fingerprint, or a wrapped driver or context error.
func (r *ProductRepository) CreateOnce(ctx context.Context, p catalog.Product, k catalog.IdempotencyKey) (catalog.Product, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return catalog.Product{}, wrapErr(ctx, "begin create", err)
	}
	// After a successful Commit, Rollback does nothing.
	defer func() { _ = tx.Rollback(ctx) }()

	// The key goes first: it is the lock. Saving the product first would do the
	// work twice before finding out.
	tag, err := tx.Exec(ctx, claimKeySQL, k.Owner, k.Key, k.Fingerprint,
		p.ID, p.Name, p.Description, int64(p.Price), p.Stock, k.ExpiresAt, k.Now)
	if err != nil {
		return catalog.Product{}, wrapErr(ctx, "claim idempotency key", err)
	}
	if tag.RowsAffected() == 0 {
		return replayProductKey(ctx, tx, k)
	}
	if _, err := tx.Exec(ctx, saveSQL, p.ID, p.Name, p.Description, int64(p.Price), p.Stock); err != nil {
		return catalog.Product{}, wrapErr(ctx, "save product", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Product{}, wrapErr(ctx, "commit create", err)
	}
	return p, nil
}

// replayProductKey reads the product saved with the live key k through tx. It returns
// catalog.ErrIdempotencyKeyReused when the fingerprints differ, or a wrapped
// driver or context error.
func replayProductKey(ctx context.Context, tx pgx.Tx, k catalog.IdempotencyKey) (catalog.Product, error) {
	var (
		sum   []byte
		p     catalog.Product
		price int64
	)
	err := tx.QueryRow(ctx, replaySQL, k.Owner, k.Key).Scan(&sum, &p.ID, &p.Name, &p.Description, &price, &p.Stock)
	if err != nil {
		return catalog.Product{}, wrapErr(ctx, "read idempotency key", err)
	}
	if !bytes.Equal(sum, k.Fingerprint) {
		return catalog.Product{}, catalog.ErrIdempotencyKeyReused
	}
	p.Price = catalog.Money(price)
	return p, nil
}
