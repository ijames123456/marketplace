// Package carttest holds the behaviour every cart.Repository must have, so that
// the memory and PostgreSQL versions are interchangeable.
package carttest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/ijames123456/marketplace/api/internal/cart"
)

// Alice and Bob are the owners the suite uses.
const (
	Alice = "u_alice"
	Bob   = "u_bob"
)

// ProductIDs returns the 30 product IDs the suite may put in a cart.
func ProductIDs() []string {
	ids := make([]string, 30)
	for i := range ids {
		ids[i] = fmt.Sprintf("p%02d", i)
	}
	return ids
}

// Factory must return a repository with EMPTY carts that no other test is
// using, in which Alice, Bob and every ID of ProductIDs exist (a database with
// foreign keys needs them).
type Factory func(t *testing.T) cart.Repository

// Run executes the whole suite on t, with a fresh repository from newRepo for
// each subtest.
func Run(t *testing.T, newRepo Factory) {
	tests := []struct {
		name string
		test func(*testing.T, cart.Repository)
	}{
		{"a new cart is empty, not nil", testEmpty},
		{"setting again replaces and keeps the position", testReplace},
		{"remove is idempotent", testRemove},
		{"users cannot touch each other's cart", testIsolation},
		{"concurrent sets of one product leave one line", testConcurrentSameLine},
		{"concurrent sets of different products all stay", testConcurrentLines},
		{"a full cart refuses a new line but not a change", testFull},
		{"concurrent adds never pass the limit", testConcurrentLimit},
		{"a finished context is reported as such", testFinishedContext},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { tc.test(t, newRepo(t)) })
	}
}

// set puts quantity of productID in the cart of userID, or stops t.
func set(t *testing.T, repo cart.Repository, userID, productID string, quantity int) {
	t.Helper()
	item := cart.Item{ProductID: productID, Quantity: quantity}
	if err := repo.SetItem(context.Background(), userID, item); err != nil {
		t.Fatalf("SetItem: %v", err)
	}
}

// items returns the cart of userID, or stops t.
func items(t *testing.T, repo cart.Repository, userID string) []cart.Item {
	t.Helper()
	got, err := repo.Items(context.Background(), userID)
	if err != nil {
		t.Fatalf("Items: %v", err)
	}
	return got
}

// assertItems fails t unless the cart of userID is exactly want, in order.
func assertItems(t *testing.T, repo cart.Repository, userID string, want ...cart.Item) {
	t.Helper()
	if got := items(t, repo, userID); !slices.Equal(got, want) {
		t.Errorf("cart of %s = %v, want %v", userID, got, want)
	}
}

// testEmpty checks the cart of a user who never added anything.
func testEmpty(t *testing.T, repo cart.Repository) {
	if got := items(t, repo, Alice); got == nil || len(got) != 0 {
		t.Errorf("Items = %#v, want an empty non-nil slice", got)
	}
}

// testReplace checks upsert and ordering.
func testReplace(t *testing.T, repo cart.Repository) {
	set(t, repo, Alice, "p02", 1)
	set(t, repo, Alice, "p01", 2)
	set(t, repo, Alice, "p02", 5)
	assertItems(t, repo, Alice, cart.Item{ProductID: "p02", Quantity: 5}, cart.Item{ProductID: "p01", Quantity: 2})
}

// testRemove removes a line twice.
func testRemove(t *testing.T, repo cart.Repository) {
	set(t, repo, Alice, "p01", 1)
	set(t, repo, Alice, "p02", 1)
	for range 2 {
		if err := repo.RemoveItem(context.Background(), Alice, "p01"); err != nil {
			t.Fatalf("RemoveItem: %v", err)
		}
	}
	assertItems(t, repo, Alice, cart.Item{ProductID: "p02", Quantity: 1})
}

// testIsolation changes Bob's cart and expects Alice's to stay.
func testIsolation(t *testing.T, repo cart.Repository) {
	set(t, repo, Alice, "p01", 1)
	set(t, repo, Bob, "p01", 3)
	set(t, repo, Bob, "p02", 3)
	if err := repo.RemoveItem(context.Background(), Bob, "p01"); err != nil {
		t.Fatalf("RemoveItem: %v", err)
	}
	assertItems(t, repo, Alice, cart.Item{ProductID: "p01", Quantity: 1})
	assertItems(t, repo, Bob, cart.Item{ProductID: "p02", Quantity: 3})
}

// concurrently runs n calls of SetItem at once for Alice, with the item that
// itemAt returns for each index. It reports errors through t.
func concurrently(t *testing.T, repo cart.Repository, n int, itemAt func(int) cart.Item) {
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			// t.Error, not Fatal: Fatal must run on the test's own goroutine.
			if err := repo.SetItem(context.Background(), Alice, itemAt(i)); err != nil {
				t.Errorf("SetItem: %v", err)
			}
		})
	}
	wg.Wait()
}

// testConcurrentSameLine races 20 first adds of one product.
func testConcurrentSameLine(t *testing.T, repo cart.Repository) {
	concurrently(t, repo, 20, func(i int) cart.Item { return cart.Item{ProductID: "p01", Quantity: i + 1} })
	got := items(t, repo, Alice)
	if len(got) != 1 || got[0].Quantity < 1 || got[0].Quantity > 20 {
		t.Errorf("Items = %v, want one line with a quantity that was sent", got)
	}
}

// testConcurrentLines races 20 adds of different products.
func testConcurrentLines(t *testing.T, repo cart.Repository) {
	ids := ProductIDs()
	concurrently(t, repo, 20, func(i int) cart.Item { return cart.Item{ProductID: ids[i], Quantity: 1} })
	if got := items(t, repo, Alice); len(got) != 20 {
		t.Errorf("got %d lines, want 20", len(got))
	}
}

// testFull fills a cart, then changes an old line and adds a new one.
func testFull(t *testing.T, repo cart.Repository) {
	ids := ProductIDs()
	for _, id := range ids[:cart.MaxLines] {
		set(t, repo, Alice, id, 1)
	}
	set(t, repo, Alice, ids[0], 2)
	err := repo.SetItem(context.Background(), Alice, cart.Item{ProductID: ids[cart.MaxLines], Quantity: 1})
	if !errors.Is(err, cart.ErrCartFull) {
		t.Errorf("SetItem = %v, want ErrCartFull", err)
	}
	if got := items(t, repo, Alice); len(got) != cart.MaxLines {
		t.Errorf("got %d lines, want %d", len(got), cart.MaxLines)
	}
	// The limit is per cart, not for the whole store.
	set(t, repo, Bob, ids[0], 1)
}

// addOrFull puts one unit of productID in Alice's cart. ErrCartFull is an
// expected answer here; any other error fails t.
func addOrFull(t *testing.T, repo cart.Repository, productID string) {
	err := repo.SetItem(context.Background(), Alice, cart.Item{ProductID: productID, Quantity: 1})
	if err != nil && !errors.Is(err, cart.ErrCartFull) {
		t.Errorf("SetItem: %v", err)
	}
}

// testConcurrentLimit races adds of more products than a cart may hold.
func testConcurrentLimit(t *testing.T, repo cart.Repository) {
	var wg sync.WaitGroup
	for _, id := range ProductIDs() {
		wg.Go(func() { addOrFull(t, repo, id) })
	}
	wg.Wait()
	if got := items(t, repo, Alice); len(got) != cart.MaxLines {
		t.Errorf("got %d lines, want %d", len(got), cart.MaxLines)
	}
}

// testFinishedContext expects every method to report a cancelled context.
func testFinishedContext(t *testing.T, repo cart.Repository) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, itemsErr := repo.Items(ctx, Alice)
	errs := map[string]error{
		"Items":      itemsErr,
		"SetItem":    repo.SetItem(ctx, Alice, cart.Item{ProductID: "p01", Quantity: 1}),
		"RemoveItem": repo.RemoveItem(ctx, Alice, "p01"),
	}
	for name, err := range errs {
		assertCanceled(t, name, err)
	}
}

// assertCanceled fails t unless err of method name is context.Canceled.
func assertCanceled(t *testing.T, name string, err error) {
	t.Helper()
	if !errors.Is(err, context.Canceled) {
		t.Errorf("%s = %v, want context.Canceled", name, err)
	}
}
