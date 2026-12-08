// Package repotest holds a contract test suite that EVERY catalog.Repository
// implementation must pass. The interface only fixes method signatures; this
// suite fixes the behaviour (what "search" means, what a missing row returns,
// how cancellation is reported), so MemoryRepository and PostgresRepository
// are interchangeable in fact, not just on paper.
//
// Like net/http/httptest it is an ordinary package that imports "testing",
// so other packages can call it from their own tests.
package repotest

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/ijames123456/marketplace/api/internal/catalog"
)

// Factory must return an EMPTY repository that no other test is using.
type Factory func(t *testing.T) catalog.Repository

var seed = []catalog.Product{
	{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth, noise cancelling", Price: 189000, Stock: 5},
	{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
	{ID: "p3", Name: "USB-C Charger", Description: "65W fast charging", Price: 99000, Stock: 12},
	{ID: "p4", Name: "100% Cotton Tee", Description: "soft_fit", Price: 45000, Stock: 3},
	{ID: "p5", Name: "หูฟังไร้สาย", Description: "บลูทูธ ตัดเสียงรบกวน", Price: 159000, Stock: 7},
}

func seeded(t *testing.T, newRepo Factory) catalog.Repository {
	t.Helper()
	repo := newRepo(t)
	for _, p := range seed {
		if err := repo.Save(context.Background(), p); err != nil {
			t.Fatalf("seeding %s: %v", p.ID, err)
		}
	}
	return repo
}

// Run executes the whole suite. Each subtest gets a fresh repository.
func Run(t *testing.T, newRepo Factory) {
	ctx := context.Background()

	t.Run("Get returns the stored product", func(t *testing.T) {
		repo := seeded(t, newRepo)
		got, err := repo.Get(ctx, "p1")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != seed[0] {
			t.Errorf("got %+v, want %+v", got, seed[0])
		}
	})

	t.Run("Get of a missing id returns ErrNotFound", func(t *testing.T) {
		repo := seeded(t, newRepo)
		_, err := repo.Get(ctx, "nope")
		if !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("want ErrNotFound, got %v", err)
		}
	})

	t.Run("Search", func(t *testing.T) {
		repo := seeded(t, newRepo)
		tests := []struct {
			name    string
			query   string
			wantIDs []string
		}{
			{"empty query returns everything, ordered by id", "", []string{"p1", "p2", "p3", "p4", "p5"}},
			{"name, case-insensitive", "HEADPHONES", []string{"p1"}},
			{"description", "bluetooth", []string{"p1"}},
			{"surrounding spaces are ignored", "  charger  ", []string{"p3"}},
			{"hyphen is an ordinary character", "usb-c", []string{"p3"}},
			{"substring in the middle of a word", "ired", []string{"p2"}},
			{"thai text", "ไร้สาย", []string{"p5"}},
			{"no match gives an empty, non-nil slice", "laptop", []string{}},
			// LIKE wildcards typed by a user must be treated as plain characters.
			{"percent is literal", "%", []string{"p4"}},
			{"percent inside a phrase", "100%", []string{"p4"}},
			{"underscore is literal", "_", []string{"p4"}},
			{"underscore does not match any char", "a_b", []string{}},
			{"backslash is literal", `\`, []string{}},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				got, err := repo.Search(ctx, catalog.SearchParams{Query: tc.query, Limit: 100})
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got == nil {
					t.Fatal("got nil slice, want non-nil (JSON would become null)")
				}
				if len(got) != len(tc.wantIDs) {
					t.Fatalf("got %d products %v, want %d %v", len(got), ids(got), len(tc.wantIDs), tc.wantIDs)
				}
				for i, id := range tc.wantIDs {
					if got[i].ID != id {
						t.Errorf("result[%d] = %q, want %q (full result: %v)", i, got[i].ID, id, ids(got))
					}
				}
			})
		}
	})

	t.Run("Search paging", func(t *testing.T) {
		search := func(t *testing.T, repo catalog.Repository, p catalog.SearchParams) []string {
			t.Helper()
			got, err := repo.Search(ctx, p)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got == nil {
				t.Fatal("got nil slice, want non-nil")
			}
			return ids(got)
		}
		check := func(t *testing.T, got, want []string) {
			t.Helper()
			if strings.Join(got, ",") != strings.Join(want, ",") {
				t.Errorf("got %v, want %v", got, want)
			}
		}

		t.Run("limit caps the result", func(t *testing.T) {
			repo := seeded(t, newRepo)
			check(t, search(t, repo, catalog.SearchParams{Limit: 2}), []string{"p1", "p2"})
		})
		t.Run("AfterID starts after the given id", func(t *testing.T) {
			repo := seeded(t, newRepo)
			check(t, search(t, repo, catalog.SearchParams{AfterID: "p2", Limit: 2}), []string{"p3", "p4"})
		})
		t.Run("AfterID need not exist", func(t *testing.T) {
			repo := seeded(t, newRepo)
			check(t, search(t, repo, catalog.SearchParams{AfterID: "p2x", Limit: 10}), []string{"p3", "p4", "p5"})
		})
		t.Run("after the last id gives an empty, non-nil slice", func(t *testing.T) {
			repo := seeded(t, newRepo)
			check(t, search(t, repo, catalog.SearchParams{AfterID: "p5", Limit: 10}), []string{})
		})
		t.Run("InStockOnly drops products with no stock", func(t *testing.T) {
			repo := seeded(t, newRepo)
			check(t, search(t, repo, catalog.SearchParams{InStockOnly: true, Limit: 10}), []string{"p1", "p3", "p4", "p5"})
		})
		t.Run("InStockOnly is applied before the limit", func(t *testing.T) {
			repo := seeded(t, newRepo)
			// p2 is out of stock: a page of 2 must still be full.
			check(t, search(t, repo, catalog.SearchParams{InStockOnly: true, AfterID: "p1", Limit: 2}), []string{"p3", "p4"})
		})
		t.Run("query, filter and cursor combine", func(t *testing.T) {
			repo := seeded(t, newRepo)
			check(t, search(t, repo, catalog.SearchParams{Query: "w", AfterID: "p1", Limit: 10}), []string{"p2", "p3"})
		})
		t.Run("walking every page returns each product exactly once", func(t *testing.T) {
			repo := seeded(t, newRepo)
			var all []string
			after := ""
			for pages := 0; pages < 10; pages++ {
				got := search(t, repo, catalog.SearchParams{AfterID: after, Limit: 2})
				if len(got) == 0 {
					break
				}
				all = append(all, got...)
				after = got[len(got)-1]
			}
			check(t, all, []string{"p1", "p2", "p3", "p4", "p5"})
		})
		t.Run("a product inserted before the cursor does not shift the next page", func(t *testing.T) {
			repo := seeded(t, newRepo)
			first := search(t, repo, catalog.SearchParams{Limit: 2})
			check(t, first, []string{"p1", "p2"})
			// With OFFSET pagination this insert would push p2 onto page 2 again.
			if err := repo.Save(ctx, catalog.Product{ID: "p0", Name: "New", Price: 1, Stock: 1}); err != nil {
				t.Fatal(err)
			}
			check(t, search(t, repo, catalog.SearchParams{AfterID: first[1], Limit: 2}), []string{"p3", "p4"})
		})
		t.Run("a limit below 1 is an error", func(t *testing.T) {
			repo := seeded(t, newRepo)
			for _, limit := range []int{0, -1} {
				if _, err := repo.Search(ctx, catalog.SearchParams{Limit: limit}); err == nil {
					t.Errorf("limit %d: want an error", limit)
				}
			}
		})
	})

	t.Run("Save inserts a new product", func(t *testing.T) {
		repo := seeded(t, newRepo)
		p := catalog.Product{ID: "p9", Name: "Desk Lamp", Description: "LED", Price: 59000, Stock: 4}
		if err := repo.Save(ctx, p); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got, err := repo.Get(ctx, "p9")
		if err != nil || got != p {
			t.Errorf("Get after Save = %+v, %v; want %+v", got, err, p)
		}
	})

	t.Run("Save with an existing id replaces it (upsert)", func(t *testing.T) {
		repo := seeded(t, newRepo)
		updated := catalog.Product{ID: "p3", Name: "USB-C Charger 100W", Description: "100W", Price: 129000, Stock: 20}
		if err := repo.Save(ctx, updated); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		got, _ := repo.Get(ctx, "p3")
		if got != updated {
			t.Errorf("got %+v, want %+v", got, updated)
		}
		all, _ := repo.Search(ctx, catalog.SearchParams{Limit: 100})
		if len(all) != len(seed) {
			t.Errorf("upsert changed the row count: %d, want %d", len(all), len(seed))
		}
	})

	t.Run("ReserveStock", func(t *testing.T) {
		tests := []struct {
			name      string
			id        string
			qty       int
			wantStock int // stock of p1 afterwards
			wantErr   error
		}{
			{"part of the stock", "p1", 2, 3, nil},
			{"all of the stock", "p1", 5, 0, nil},
			{"more than the stock changes nothing", "p1", 6, 5, catalog.ErrInsufficientStock},
			{"beyond 32 bits is still just too many", "p1", math.MaxInt32 + 1, 5, catalog.ErrInsufficientStock},
			{"unknown product", "nope", 1, 5, catalog.ErrNotFound},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				repo := seeded(t, newRepo)
				got, err := repo.ReserveStock(ctx, tc.id, tc.qty)
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				stored, _ := repo.Get(ctx, "p1")
				if stored.Stock != tc.wantStock {
					t.Errorf("stored stock = %d, want %d", stored.Stock, tc.wantStock)
				}
				if tc.wantErr == nil && got != stored {
					t.Errorf("returned %+v, stored %+v", got, stored)
				}
			})
		}
	})

	t.Run("ReserveStock rejects qty below 1", func(t *testing.T) {
		repo := seeded(t, newRepo)
		for _, qty := range []int{0, -1} {
			if _, err := repo.ReserveStock(ctx, "p1", qty); err == nil {
				t.Errorf("qty %d: want an error", qty)
			}
		}
		if got, _ := repo.Get(ctx, "p1"); got.Stock != 5 {
			t.Errorf("stock = %d, want 5", got.Stock)
		}
	})

	t.Run("concurrent ReserveStock never oversells", func(t *testing.T) {
		repo := seeded(t, newRepo) // p1 has 5
		const buyers = 20
		start := make(chan struct{})
		results := make(chan error, buyers)
		for range buyers {
			go func() {
				<-start // release everyone together to make them collide
				_, err := repo.ReserveStock(ctx, "p1", 1)
				results <- err // t.Fatal must not be called from this goroutine
			}()
		}
		close(start)

		sold := 0
		for range buyers {
			switch err := <-results; {
			case err == nil:
				sold++
			case !errors.Is(err, catalog.ErrInsufficientStock):
				t.Errorf("unexpected error: %v", err)
			}
		}
		got, _ := repo.Get(ctx, "p1")
		if sold != 5 || got.Stock != 0 {
			t.Errorf("sold %d, stock left %d; want 5 sold, 0 left", sold, got.Stock)
		}
	})

	t.Run("ReserveMany", func(t *testing.T) {
		// Seed stock: p1 = 5, p2 = 0, p3 = 12.
		tests := []struct {
			name    string
			items   []catalog.Reservation
			wantErr error
			wantP1  int
			wantP3  int
		}{
			{"all items available", []catalog.Reservation{{ID: "p1", Qty: 2}, {ID: "p3", Qty: 3}}, nil, 3, 9},
			{"one sold out changes nothing", []catalog.Reservation{{ID: "p1", Qty: 1}, {ID: "p2", Qty: 1}}, catalog.ErrInsufficientStock, 5, 12},
			{"one unknown changes nothing", []catalog.Reservation{{ID: "p1", Qty: 1}, {ID: "zz", Qty: 1}}, catalog.ErrNotFound, 5, 12},
			{"the same product twice adds up", []catalog.Reservation{{ID: "p1", Qty: 3}, {ID: "p1", Qty: 3}}, catalog.ErrInsufficientStock, 5, 12},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				repo := seeded(t, newRepo)
				if err := repo.ReserveMany(ctx, tc.items); !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				p1, _ := repo.Get(ctx, "p1")
				p3, _ := repo.Get(ctx, "p3")
				if p1.Stock != tc.wantP1 || p3.Stock != tc.wantP3 {
					t.Errorf("stock p1=%d p3=%d, want %d and %d", p1.Stock, p3.Stock, tc.wantP1, tc.wantP3)
				}
			})
		}
	})

	// Two carts listing the same products in opposite order is the classic way
	// to deadlock: each holds one row and waits for the other.
	t.Run("concurrent ReserveMany in opposite order does not deadlock", func(t *testing.T) {
		repo := seeded(t, newRepo)
		for _, id := range []string{"p1", "p3"} {
			if err := repo.Save(ctx, catalog.Product{ID: id, Name: "x", Price: 1, Stock: 1000}); err != nil {
				t.Fatal(err)
			}
		}
		const carts = 40
		results := make(chan error, carts)
		for i := range carts {
			items := []catalog.Reservation{{ID: "p1", Qty: 1}, {ID: "p3", Qty: 1}}
			if i%2 == 1 {
				items[0], items[1] = items[1], items[0]
			}
			go func() { results <- repo.ReserveMany(ctx, items) }()
		}
		for range carts {
			if err := <-results; err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}
		p1, _ := repo.Get(ctx, "p1")
		p3, _ := repo.Get(ctx, "p3")
		if p1.Stock != 1000-carts || p3.Stock != 1000-carts {
			t.Errorf("stock p1=%d p3=%d, want %d", p1.Stock, p3.Stock, 1000-carts)
		}
	})

	t.Run("a finished context is reported as such", func(t *testing.T) {
		repo := seeded(t, newRepo)
		cancelled, cancel := context.WithCancel(context.Background())
		cancel()

		if _, err := repo.Get(cancelled, "p1"); !errors.Is(err, context.Canceled) {
			t.Errorf("Get: want context.Canceled, got %v", err)
		}
		if _, err := repo.Search(cancelled, catalog.SearchParams{Limit: 10}); !errors.Is(err, context.Canceled) {
			t.Errorf("Search: want context.Canceled, got %v", err)
		}
		if err := repo.Save(cancelled, seed[0]); !errors.Is(err, context.Canceled) {
			t.Errorf("Save: want context.Canceled, got %v", err)
		}
		if _, err := repo.ReserveStock(cancelled, "p1", 1); !errors.Is(err, context.Canceled) {
			t.Errorf("ReserveStock: want context.Canceled, got %v", err)
		}
		if err := repo.ReserveMany(cancelled, []catalog.Reservation{{ID: "p1", Qty: 1}}); !errors.Is(err, context.Canceled) {
			t.Errorf("ReserveMany: want context.Canceled, got %v", err)
		}
	})
}

func ids(ps []catalog.Product) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}
