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

// seed is the data every subtest starts from (see seeded). p4 holds the LIKE
// wildcards % and _, p5 holds Thai text.
var seed = []catalog.Product{
	{ID: "p1", Name: "Wireless Headphones", Description: "Bluetooth, noise cancelling", Price: 189000, Stock: 5},
	{ID: "p2", Name: "Wired Earbuds", Description: "3.5mm jack", Price: 29000, Stock: 0},
	{ID: "p3", Name: "USB-C Charger", Description: "65W fast charging", Price: 99000, Stock: 12},
	{ID: "p4", Name: "100% Cotton Tee", Description: "soft_fit", Price: 45000, Stock: 3},
	{ID: "p5", Name: "หูฟังไร้สาย", Description: "บลูทูธ ตัดเสียงรบกวน", Price: 159000, Stock: 7},
}

// seeded returns a new repository from newRepo, filled with seed. It stops t
// with Fatal if any Save fails.
func seeded(t *testing.T, newRepo Factory) catalog.Repository {
	t.Helper()
	repo := newRepo(t)
	for _, p := range seed {
		saveOrFatal(t, repo, p)
	}
	return repo
}

// saveOrFatal stores p in repo and stops t with Fatal if that fails.
func saveOrFatal(t *testing.T, repo catalog.Repository, p catalog.Product) {
	t.Helper()
	if err := repo.Save(context.Background(), p); err != nil {
		t.Fatalf("seeding %s: %v", p.ID, err)
	}
}

// suiteTest is one test of the suite. It gets the Factory so it can build
// its own fresh repository.
type suiteTest func(t *testing.T, newRepo Factory)

// bind turns a suiteTest into the func(*testing.T) that t.Run expects, with
// newRepo filled in.
func bind(newRepo Factory, test suiteTest) func(*testing.T) {
	return func(t *testing.T) { test(t, newRepo) }
}

// Run executes the whole suite. Each subtest gets a fresh repository.
// t is the parent test and newRepo builds an empty repository; it returns
// nothing and reports failures through t.
func Run(t *testing.T, newRepo Factory) {
	t.Run("Get returns the stored product", bind(newRepo, testGetStored))
	t.Run("Get of a missing id returns ErrNotFound", bind(newRepo, testGetMissing))
	t.Run("Search", bind(newRepo, testSearch))
	t.Run("Search paging", bind(newRepo, testSearchPaging))
	t.Run("Search by price", bind(newRepo, testSearchByPrice))
	t.Run("Save inserts a new product", bind(newRepo, testSaveInserts))
	t.Run("Save with an existing id replaces it (upsert)", bind(newRepo, testSaveUpserts))
	t.Run("ReserveStock", bind(newRepo, testReserveStock))
	t.Run("ReserveStock rejects qty below 1", bind(newRepo, testReserveStockRejectsBadQty))
	t.Run("concurrent ReserveStock never oversells", bind(newRepo, testConcurrentReserveStock))
	t.Run("ReserveMany", bind(newRepo, testReserveMany))
	// Two carts listing the same products in opposite order is the classic way
	// to deadlock: each holds one row and waits for the other.
	t.Run("concurrent ReserveMany in opposite order does not deadlock", bind(newRepo, testReserveManyNoDeadlock))
	t.Run("CreateOnce replays the first product", bind(newRepo, testCreateOnceReplay))
	t.Run("CreateOnce refuses a key with other input", bind(newRepo, testCreateOnceReused))
	t.Run("CreateOnce keys are per owner", bind(newRepo, testCreateOnceScope))
	t.Run("CreateOnce forgets an expired key", bind(newRepo, testCreateOnceExpiry))
	t.Run("concurrent CreateOnce creates one product", bind(newRepo, testCreateOnceConcurrent))
	t.Run("concurrent CreateOnce over an expired key creates one product", bind(newRepo, testCreateOnceConcurrentExpired))
	t.Run("concurrent CreateOnce with other input has one winner", bind(newRepo, testCreateOnceConcurrentReused))
	t.Run("a finished context is reported as such", bind(newRepo, testFinishedContext))
}

// testGetStored checks that Get returns exactly the seeded product.
func testGetStored(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	got, err := repo.Get(context.Background(), "p1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != seed[0] {
		t.Errorf("got %+v, want %+v", got, seed[0])
	}
}

// testGetMissing checks that Get of an unknown ID returns ErrNotFound.
func testGetMissing(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	_, err := repo.Get(context.Background(), "nope")
	if !errors.Is(err, catalog.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

// searchCase is one row of testSearch.
type searchCase struct {
	name    string
	query   string
	wantIDs []string
}

// testSearch checks what a query matches: case, spaces, Thai text, and LIKE
// wildcards that must be ordinary characters.
func testSearch(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	tests := []searchCase{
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
		t.Run(tc.name, func(t *testing.T) { runSearchCase(t, repo, tc) })
	}
}

// runSearchCase searches repo for tc.query and checks the IDs, in order.
func runSearchCase(t *testing.T, repo catalog.Repository, tc searchCase) {
	got, err := repo.Search(context.Background(), catalog.SearchParams{Query: tc.query, Limit: 100})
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
		assertIDAt(t, got, i, id)
	}
}

// assertIDAt reports an error through t unless got[i].ID equals want. The
// caller must make sure i is in range.
func assertIDAt(t *testing.T, got []catalog.Product, i int, want string) {
	t.Helper()
	if got[i].ID != want {
		t.Errorf("result[%d] = %q, want %q (full result: %v)", i, got[i].ID, want, ids(got))
	}
}

// priceCase is one price-filtered search and the IDs it must return.
type priceCase struct {
	name   string
	params catalog.SearchParams
	want   []string
}

// testSearchByPrice checks that both price bounds are inclusive, optional and
// applied before the limit. It reports through t.
func testSearchByPrice(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	cases := []priceCase{
		{"bounds are inclusive", catalog.SearchParams{MinPrice: 99000, MaxPrice: 189000, Limit: 10}, []string{"p1", "p3", "p5"}},
		{"no lower bound", catalog.SearchParams{MaxPrice: 50000, Limit: 10}, []string{"p2", "p4"}},
		{"no upper bound", catalog.SearchParams{MinPrice: 159000, Limit: 10}, []string{"p1", "p5"}},
		{"applied before the limit", catalog.SearchParams{MaxPrice: 50000, Limit: 1}, []string{"p2"}},
		{"applied after the cursor", catalog.SearchParams{MaxPrice: 50000, AfterID: "p2", Limit: 1}, []string{"p4"}},
		{"combines with query and stock", catalog.SearchParams{Query: "headphones", MaxPrice: 200000, InStockOnly: true, Limit: 10}, []string{"p1"}},
		{"excludes a match above the bound", catalog.SearchParams{Query: "headphones", MaxPrice: 150000, InStockOnly: true, Limit: 10}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) { runPriceCase(t, repo, tc) })
	}
}

// runPriceCase searches repo with tc.params and reports through t when the IDs
// differ from tc.want.
func runPriceCase(t *testing.T, repo catalog.Repository, tc priceCase) {
	got, err := repo.Search(context.Background(), tc.params)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != len(tc.want) {
		t.Fatalf("got %+v, want ids %v", got, tc.want)
	}
	for i, id := range tc.want {
		assertIDAt(t, got, i, id)
	}
}

// testSearchPaging checks Limit, AfterID and InStockOnly, alone and combined.
func testSearchPaging(t *testing.T, newRepo Factory) {
	t.Run("limit caps the result", bind(newRepo, testPagingLimit))
	t.Run("AfterID starts after the given id", bind(newRepo, testPagingAfterID))
	t.Run("AfterID need not exist", bind(newRepo, testPagingAfterMissingID))
	t.Run("after the last id gives an empty, non-nil slice", bind(newRepo, testPagingAfterLast))
	t.Run("InStockOnly drops products with no stock", bind(newRepo, testPagingInStockOnly))
	t.Run("InStockOnly is applied before the limit", bind(newRepo, testPagingInStockBeforeLimit))
	t.Run("query, filter and cursor combine", bind(newRepo, testPagingCombined))
	t.Run("walking every page returns each product exactly once", bind(newRepo, testPagingWalk))
	t.Run("a product inserted before the cursor does not shift the next page", bind(newRepo, testPagingInsertBeforeCursor))
	t.Run("a limit below 1 is an error", bind(newRepo, testPagingBadLimit))
}

// searchIDs runs repo.Search with p and returns the IDs found. It stops t
// with Fatal on an error or a nil slice.
func searchIDs(t *testing.T, repo catalog.Repository, p catalog.SearchParams) []string {
	t.Helper()
	got, err := repo.Search(context.Background(), p)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got == nil {
		t.Fatal("got nil slice, want non-nil")
	}
	return ids(got)
}

// checkIDs reports an error through t unless got and want hold the same IDs
// in the same order.
func checkIDs(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got %v, want %v", got, want)
	}
}

// testPagingLimit checks that Limit caps the number of results.
func testPagingLimit(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{Limit: 2}), []string{"p1", "p2"})
}

// testPagingAfterID checks that results start right after AfterID.
func testPagingAfterID(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{AfterID: "p2", Limit: 2}), []string{"p3", "p4"})
}

// testPagingAfterMissingID checks that AfterID works even if no product has it.
func testPagingAfterMissingID(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{AfterID: "p2x", Limit: 10}), []string{"p3", "p4", "p5"})
}

// testPagingAfterLast checks that paging past the end gives an empty slice.
func testPagingAfterLast(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{AfterID: "p5", Limit: 10}), []string{})
}

// testPagingInStockOnly checks that InStockOnly drops products with stock 0.
func testPagingInStockOnly(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{InStockOnly: true, Limit: 10}), []string{"p1", "p3", "p4", "p5"})
}

// testPagingInStockBeforeLimit checks that filtering happens before the limit.
func testPagingInStockBeforeLimit(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	// p2 is out of stock: a page of 2 must still be full.
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{InStockOnly: true, AfterID: "p1", Limit: 2}), []string{"p3", "p4"})
}

// testPagingCombined checks Query and AfterID together.
func testPagingCombined(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{Query: "w", AfterID: "p1", Limit: 10}), []string{"p2", "p3"})
}

// testPagingWalk follows the cursor page by page (at most 10 pages) and
// checks that every product appears exactly once.
func testPagingWalk(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	var all []string
	after, more := "", true
	// The "more" check sits in the loop condition, so an empty page ends the
	// walk without an if nested inside the loop.
	for pages := 0; pages < 10 && more; pages++ {
		all, after, more = appendNextPage(t, repo, all, after)
	}
	checkIDs(t, all, []string{"p1", "p2", "p3", "p4", "p5"})
}

// appendNextPage fetches the page of 2 after the ID after and appends its IDs
// to all. It returns the new all, the cursor for the next page, and false when
// the page was empty (the walk is over).
func appendNextPage(t *testing.T, repo catalog.Repository, all []string, after string) ([]string, string, bool) {
	t.Helper()
	got := searchIDs(t, repo, catalog.SearchParams{AfterID: after, Limit: 2})
	if len(got) == 0 {
		return all, after, false
	}
	return append(all, got...), got[len(got)-1], true
}

// testPagingInsertBeforeCursor checks that a row inserted before the cursor
// does not make the next page repeat a product.
func testPagingInsertBeforeCursor(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	first := searchIDs(t, repo, catalog.SearchParams{Limit: 2})
	checkIDs(t, first, []string{"p1", "p2"})
	// With OFFSET pagination this insert would push p2 onto page 2 again.
	if err := repo.Save(context.Background(), catalog.Product{ID: "p0", Name: "New", Price: 1, Stock: 1}); err != nil {
		t.Fatal(err)
	}
	checkIDs(t, searchIDs(t, repo, catalog.SearchParams{AfterID: first[1], Limit: 2}), []string{"p3", "p4"})
}

// testPagingBadLimit checks that a Limit of 0 or -1 is an error.
func testPagingBadLimit(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	for _, limit := range []int{0, -1} {
		assertSearchLimitRejected(t, repo, limit)
	}
}

// assertSearchLimitRejected reports an error through t unless searching repo
// with limit fails.
func assertSearchLimitRejected(t *testing.T, repo catalog.Repository, limit int) {
	t.Helper()
	if _, err := repo.Search(context.Background(), catalog.SearchParams{Limit: limit}); err == nil {
		t.Errorf("limit %d: want an error", limit)
	}
}

// testSaveInserts checks that Save of a new ID can be read back with Get.
func testSaveInserts(t *testing.T, newRepo Factory) {
	ctx := context.Background()
	repo := seeded(t, newRepo)
	p := catalog.Product{ID: "p9", Name: "Desk Lamp", Description: "LED", Price: 59000, Stock: 4}
	if err := repo.Save(ctx, p); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got, err := repo.Get(ctx, "p9")
	if err != nil || got != p {
		t.Errorf("Get after Save = %+v, %v; want %+v", got, err, p)
	}
}

// testSaveUpserts checks that Save of an existing ID replaces the product
// without adding a row.
func testSaveUpserts(t *testing.T, newRepo Factory) {
	ctx := context.Background()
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
}

// reserveStockCase is one row of testReserveStock.
type reserveStockCase struct {
	name      string
	id        string
	qty       int
	wantStock int // stock of p1 afterwards
	wantErr   error
}

// testReserveStock checks success, sold out, a huge qty and an unknown ID.
func testReserveStock(t *testing.T, newRepo Factory) {
	tests := []reserveStockCase{
		{"part of the stock", "p1", 2, 3, nil},
		{"all of the stock", "p1", 5, 0, nil},
		{"more than the stock changes nothing", "p1", 6, 5, catalog.ErrInsufficientStock},
		{"beyond 32 bits is still just too many", "p1", math.MaxInt32 + 1, 5, catalog.ErrInsufficientStock},
		{"unknown product", "nope", 1, 5, catalog.ErrNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runReserveStockCase(t, newRepo, tc) })
	}
}

// runReserveStockCase reserves on a fresh seeded repository and checks the
// error, p1's stored stock, and (on success) that the returned product is
// the stored one.
func runReserveStockCase(t *testing.T, newRepo Factory, tc reserveStockCase) {
	ctx := context.Background()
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
}

// testReserveStockRejectsBadQty checks that qty 0 and -1 are errors and do
// not change p1's stock.
func testReserveStockRejectsBadQty(t *testing.T, newRepo Factory) {
	repo := seeded(t, newRepo)
	for _, qty := range []int{0, -1} {
		assertReserveQtyRejected(t, repo, qty)
	}
	if got, _ := repo.Get(context.Background(), "p1"); got.Stock != 5 {
		t.Errorf("stock = %d, want 5", got.Stock)
	}
}

// assertReserveQtyRejected reports an error through t unless reserving qty
// units of p1 fails.
func assertReserveQtyRejected(t *testing.T, repo catalog.Repository, qty int) {
	t.Helper()
	if _, err := repo.ReserveStock(context.Background(), "p1", qty); err == nil {
		t.Errorf("qty %d: want an error", qty)
	}
}

// testConcurrentReserveStock lets 20 goroutines buy one unit of p1 (stock 5)
// at the same moment and checks that exactly 5 succeed.
func testConcurrentReserveStock(t *testing.T, newRepo Factory) {
	ctx := context.Background()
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
		sold += countSale(t, <-results)
	}
	got, _ := repo.Get(ctx, "p1")
	if sold != 5 || got.Stock != 0 {
		t.Errorf("sold %d, stock left %d; want 5 sold, 0 left", sold, got.Stock)
	}
}

// countSale returns 1 for a successful reservation (err == nil) and 0
// otherwise. Any error other than ErrInsufficientStock is reported through t.
func countSale(t *testing.T, err error) int {
	t.Helper()
	switch {
	case err == nil:
		return 1
	case !errors.Is(err, catalog.ErrInsufficientStock):
		t.Errorf("unexpected error: %v", err)
	}
	return 0
}

// reserveManyCase is one row of testReserveMany.
type reserveManyCase struct {
	name    string
	items   []catalog.Reservation
	wantErr error
	wantP1  int
	wantP3  int
}

// testReserveMany checks all-or-nothing: one bad item leaves every stock as
// it was.
func testReserveMany(t *testing.T, newRepo Factory) {
	// Seed stock: p1 = 5, p2 = 0, p3 = 12.
	tests := []reserveManyCase{
		{"all items available", []catalog.Reservation{{ID: "p1", Qty: 2}, {ID: "p3", Qty: 3}}, nil, 3, 9},
		{"one sold out changes nothing", []catalog.Reservation{{ID: "p1", Qty: 1}, {ID: "p2", Qty: 1}}, catalog.ErrInsufficientStock, 5, 12},
		{"one unknown changes nothing", []catalog.Reservation{{ID: "p1", Qty: 1}, {ID: "zz", Qty: 1}}, catalog.ErrNotFound, 5, 12},
		{"the same product twice adds up", []catalog.Reservation{{ID: "p1", Qty: 3}, {ID: "p1", Qty: 3}}, catalog.ErrInsufficientStock, 5, 12},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { runReserveManyCase(t, newRepo, tc) })
	}
}

// runReserveManyCase reserves tc.items on a fresh seeded repository and
// checks the error and the stock of p1 and p3 afterwards.
func runReserveManyCase(t *testing.T, newRepo Factory, tc reserveManyCase) {
	ctx := context.Background()
	repo := seeded(t, newRepo)
	if err := repo.ReserveMany(ctx, tc.items); !errors.Is(err, tc.wantErr) {
		t.Fatalf("err = %v, want %v", err, tc.wantErr)
	}
	p1, _ := repo.Get(ctx, "p1")
	p3, _ := repo.Get(ctx, "p3")
	if p1.Stock != tc.wantP1 || p3.Stock != tc.wantP3 {
		t.Errorf("stock p1=%d p3=%d, want %d and %d", p1.Stock, p3.Stock, tc.wantP1, tc.wantP3)
	}
}

// testReserveManyNoDeadlock runs 40 carts at once, half of them listing p1
// and p3 in the opposite order, and checks that all finish and all count.
func testReserveManyNoDeadlock(t *testing.T, newRepo Factory) {
	ctx := context.Background()
	repo := seeded(t, newRepo)
	for _, id := range []string{"p1", "p3"} {
		restock(t, repo, id)
	}
	const carts = 40
	results := make(chan error, carts)
	for i := range carts {
		items := cartItems(i)
		go func() { results <- repo.ReserveMany(ctx, items) }()
	}
	for range carts {
		assertNoError(t, <-results)
	}
	p1, _ := repo.Get(ctx, "p1")
	p3, _ := repo.Get(ctx, "p3")
	if p1.Stock != 1000-carts || p3.Stock != 1000-carts {
		t.Errorf("stock p1=%d p3=%d, want %d", p1.Stock, p3.Stock, 1000-carts)
	}
}

// restock replaces product id with one that has 1000 units. It stops t with
// Fatal if Save fails.
func restock(t *testing.T, repo catalog.Repository, id string) {
	t.Helper()
	if err := repo.Save(context.Background(), catalog.Product{ID: id, Name: "x", Price: 1, Stock: 1000}); err != nil {
		t.Fatal(err)
	}
}

// cartItems returns one unit each of p1 and p3 for cart number i: in that
// order for an even i, reversed for an odd i.
func cartItems(i int) []catalog.Reservation {
	items := []catalog.Reservation{{ID: "p1", Qty: 1}, {ID: "p3", Qty: 1}}
	if i%2 == 1 {
		items[0], items[1] = items[1], items[0]
	}
	return items
}

// assertNoError reports err through t when it is not nil.
func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

// testFinishedContext checks that every method reports context.Canceled when
// called with a context that is already cancelled.
func testFinishedContext(t *testing.T, newRepo Factory) {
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
}

// ids returns the IDs of ps, in the same order.
func ids(ps []catalog.Product) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}
