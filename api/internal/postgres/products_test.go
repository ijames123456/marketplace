package postgres

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ijames123456/marketplace/api/internal/catalog"
	"github.com/ijames123456/marketplace/api/internal/catalog/repotest"
)

// testDSN returns TEST_DATABASE_URL, or skips t when it is not set.
//
// These are INTEGRATION tests: they need a real PostgreSQL with migrations
// applied. They are skipped unless TEST_DATABASE_URL is set, so a plain
// `go test ./...` still works on a machine without a database.
//
//	TEST_DATABASE_URL='postgres://marketplace:dev@127.0.0.1:5432/marketplace_test?sslmode=disable' \
//	    go test -count=1 ./internal/postgres/
func testDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set: skipping PostgreSQL integration tests (see lesson 3)")
	}
	return dsn
}

// newTestPool opens the test database. It stops t with Fatal if the database
// cannot be reached or its name does not end in _test, because callers delete
// every row. It returns the pool, which is closed when t ends.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	pool, err := Open(ctx, testDSN(t))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(pool.Close)

	var db string
	if err := pool.QueryRow(ctx, "SELECT current_database()").Scan(&db); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if !strings.HasSuffix(db, "_test") {
		t.Fatalf("refusing to TRUNCATE database %q: its name must end with _test", db)
	}
	return pool
}

// truncate runs the TRUNCATE statement sql on pool, or stops t with Fatal.
func truncate(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("truncate (did you run scripts/migrate.sh on this database?): %v", err)
	}
}

// newTestRepo returns a repository over an EMPTY products table.
func newTestRepo(t *testing.T) *ProductRepository {
	t.Helper()
	pool := newTestPool(t)
	truncate(t, pool, "TRUNCATE cart_items, products")
	return NewProductRepository(pool)
}

// Do not use t.Parallel() in this package: all tests share the same tables.

// TestRepositoryContract runs the repotest suite against PostgreSQL, with an
// empty table per subtest. t is the test; it returns nothing.
//
// The same suite MemoryRepository passes. If both pass, they are interchangeable.
func TestRepositoryContract(t *testing.T) {
	testDSN(t) // skip the whole test early, not subtest by subtest
	repotest.Run(t, func(t *testing.T) catalog.Repository {
		return newTestRepo(t)
	})
}

// TestDatabaseRejectsInvalidData saves products that break the CHECK
// constraints and expects every Save to fail. t is the test.
//
// The CHECK constraints are the safety net behind Service.Validate. Service
// never lets such data through, so this proves the net itself is there.
func TestDatabaseRejectsInvalidData(t *testing.T) {
	repo := newTestRepo(t)

	tests := []struct {
		name string
		p    catalog.Product
	}{
		{"empty id", catalog.Product{ID: "", Name: "x", Price: 1, Stock: 1}},
		{"blank name", catalog.Product{ID: "a", Name: "   ", Price: 1, Stock: 1}},
		{"zero price", catalog.Product{ID: "b", Name: "x", Price: 0, Stock: 1}},
		{"negative stock", catalog.Product{ID: "c", Name: "x", Price: 1, Stock: -1}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { assertSaveRejected(t, repo, tc.p) })
	}
}

// assertSaveRejected stops t with Fatal if repo accepts p.
func assertSaveRejected(t *testing.T, repo *ProductRepository, p catalog.Product) {
	if err := repo.Save(context.Background(), p); err == nil {
		t.Fatal("expected the database to reject this product")
	}
}
