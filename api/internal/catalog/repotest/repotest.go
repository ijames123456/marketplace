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
	})
}

func ids(ps []catalog.Product) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}
