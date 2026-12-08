package repotest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// The owners the suite uses. A repository with a foreign key to users must
// create them in its Factory.
const (
	Alice = "u_alice"
	Bob   = "u_bob"
)

// start is the fixed time of the first request; the suite never reads a clock.
var start = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// idemKey returns a key of owner made at the time now, for input marked by mark
// (equal marks mean equal input).
func idemKey(owner, key string, mark byte, now time.Time) catalog.IdempotencyKey {
	return catalog.IdempotencyKey{
		Owner: owner, Key: key, Fingerprint: bytes.Repeat([]byte{mark}, 32),
		Now: now, ExpiresAt: now.Add(catalog.IdempotencyTTL),
	}
}

// candidate returns a valid product with the given id.
func candidate(id string) catalog.Product {
	return catalog.Product{ID: id, Name: "Keyboard", Description: "brown", Price: 100, Stock: 3}
}

// mustCreateOnce calls CreateOnce and returns the product, or stops t.
func mustCreateOnce(t *testing.T, repo catalog.Repository, p catalog.Product, k catalog.IdempotencyKey) catalog.Product {
	t.Helper()
	got, err := repo.CreateOnce(context.Background(), p, k)
	if err != nil {
		t.Fatalf("CreateOnce: %v", err)
	}
	return got
}

// assertStored checks that repo holds exactly the products with the ids want.
func assertStored(t *testing.T, repo catalog.Repository, want ...string) {
	t.Helper()
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{Limit: 100}), want)
}

// testCreateOnceReplay checks that a repeated key stores nothing new and
// returns the product as first created, even after its stock has changed.
func testCreateOnceReplay(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	first := mustCreateOnce(t, repo, candidate("p1"), idemKey(Alice, "k", 1, start))
	if first != candidate("p1") {
		t.Fatalf("first = %+v, want %+v", first, candidate("p1"))
	}
	if _, err := repo.ReserveStock(context.Background(), "p1", 2); err != nil {
		t.Fatalf("ReserveStock: %v", err)
	}
	again := mustCreateOnce(t, repo, candidate("p2"), idemKey(Alice, "k", 1, start.Add(time.Hour)))
	if again != first {
		t.Errorf("replay = %+v, want %+v", again, first)
	}
	assertStored(t, repo, "p1")
}

// testCreateOnceReused checks that a live key with other input is refused.
func testCreateOnceReused(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	mustCreateOnce(t, repo, candidate("p1"), idemKey(Alice, "k", 1, start))
	_, err := repo.CreateOnce(context.Background(), candidate("p2"), idemKey(Alice, "k", 2, start))
	if !errors.Is(err, catalog.ErrIdempotencyKeyReused) {
		t.Errorf("err = %v, want ErrIdempotencyKeyReused", err)
	}
	assertStored(t, repo, "p1")
}

// testCreateOnceScope checks that owners do not share keys.
func testCreateOnceScope(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	mustCreateOnce(t, repo, candidate("p1"), idemKey(Alice, "k", 1, start))
	bob := mustCreateOnce(t, repo, candidate("p2"), idemKey(Bob, "k", 1, start))
	if bob.ID != "p2" {
		t.Errorf("Bob got %q, want his own p2", bob.ID)
	}
	assertStored(t, repo, "p1", "p2")
}

// testCreateOnceExpiry checks that a key counts as new from its expiry time on,
// and that the renewed key then replays the new product.
func testCreateOnceExpiry(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	mustCreateOnce(t, repo, candidate("p1"), idemKey(Alice, "k", 1, start))
	later := start.Add(catalog.IdempotencyTTL)
	second := mustCreateOnce(t, repo, candidate("p2"), idemKey(Alice, "k", 2, later))
	third := mustCreateOnce(t, repo, candidate("p3"), idemKey(Alice, "k", 2, later.Add(time.Minute)))
	if second.ID != "p2" || third.ID != "p2" {
		t.Errorf("got %q then %q, want p2 twice", second.ID, third.ID)
	}
	assertStored(t, repo, "p1", "p2")
}

// concurrentCalls is how many goroutines race for one key.
const concurrentCalls = 20

// raceCreateOnce starts concurrentCalls calls with one key at the same moment,
// all made at the time now. mark gives the input mark of call i. It returns
// every product and error.
func raceCreateOnce(repo catalog.Repository, now time.Time, mark func(i int) byte) ([]catalog.Product, []error) {
	got := make([]catalog.Product, concurrentCalls)
	errs := make([]error, concurrentCalls)
	gate := make(chan struct{})
	var wg sync.WaitGroup
	for i := range concurrentCalls {
		wg.Go(func() {
			<-gate
			p := candidate(fmt.Sprintf("p%02d", i))
			got[i], errs[i] = repo.CreateOnce(context.Background(), p, idemKey(Alice, "k", mark(i), now))
		})
	}
	close(gate)
	wg.Wait()
	return got, errs
}

// testCreateOnceConcurrent checks that racing retries create one product and
// all receive it.
func testCreateOnceConcurrent(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	got, errs := raceCreateOnce(repo, start, func(int) byte { return 1 })
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("CreateOnce: %v", err)
	}
	for _, p := range got {
		assertSameProduct(t, p, got[0])
	}
	assertStored(t, repo, got[0].ID)
}

// testCreateOnceConcurrentExpired is the same race over an expired key. In SQL
// this is another path: an existing row is taken over instead of inserted.
func testCreateOnceConcurrentExpired(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	mustCreateOnce(t, repo, candidate("old"), idemKey(Alice, "k", 1, start))
	got, errs := raceCreateOnce(repo, start.Add(catalog.IdempotencyTTL), func(int) byte { return 2 })
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("CreateOnce: %v", err)
	}
	for _, p := range got {
		assertSameProduct(t, p, got[0])
	}
	assertStored(t, repo, "old", got[0].ID)
}

// assertSameProduct reports through t when got differs from want.
func assertSameProduct(t *testing.T, got, want catalog.Product) {
	t.Helper()
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// testCreateOnceConcurrentReused checks that when racing calls carry different
// input, one wins and every other is refused.
func testCreateOnceConcurrentReused(t *testing.T, newRepo Factory) {
	repo := newRepo(t)
	_, errs := raceCreateOnce(repo, start, func(i int) byte { return byte(i + 1) })
	won := 0
	for _, err := range errs {
		won += countWinner(t, err)
	}
	if won != 1 {
		t.Errorf("%d calls succeeded, want 1", won)
	}
	if n := len(searchIDs(t, repo, catalog.SearchParams{Limit: 100})); n != 1 {
		t.Errorf("%d products stored, want 1", n)
	}
}

// countWinner returns 1 for a nil err and 0 otherwise; any error other than
// ErrIdempotencyKeyReused is reported through t.
func countWinner(t *testing.T, err error) int {
	t.Helper()
	if err == nil {
		return 1
	}
	if !errors.Is(err, catalog.ErrIdempotencyKeyReused) {
		t.Errorf("err = %v, want ErrIdempotencyKeyReused", err)
	}
	return 0
}
