package shop_test

import (
	"context"
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/gentest/shop"
	"github.com/epistemer/models/listing"
	"github.com/epistemer/models/migrate/migratetest"
)

// queries returns a pool on a database of the test's own, with the shop
// fixture's migrations applied and its listing rows loaded, dropped at the
// end (migratetest). The test is skipped without MODELS_TEST_DATABASE_URL;
// CI sets it on Linux.
func queries(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := migratetest.Pool(t, os.Getenv("MODELS_TEST_DATABASE_URL"), os.DirFS("../../testdata/shop/migrations"))
	migratetest.Fixtures(t, pool, os.DirFS("../../testdata/shop/fixtures"), "listing.sql")
	return pool
}

// counting is sqlc's DBTX, counting the count statements (the only
// QueryRow a listing runs) and running before ahead of each.
type counting struct {
	shop.DBTX
	counts int
	before func()
}

func (c *counting) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.counts++
	if c.before != nil {
		c.before()
	}
	return c.DBTX.QueryRow(ctx, sql, args...)
}

// table stands for a table package's own state: it implements
// listing.Source, as a table would (models' interface §4.4).
type table struct {
	status shop.OrderStatus
	page   int
}

func (t table) ListingQuery() listing.Query {
	return listing.Query{
		Filters: []listing.Filter{filter("status", listing.Eq, t.status)},
		Sort:    []listing.Sort{{Column: "id"}},
		Limit:   2,
		Offset:  2 * t.page,
	}
}

func TestListingSource(t *testing.T) {
	q := shop.New(queries(t))
	rows, total, err := q.ListShopOrderListView(t.Context(), table{status: shop.OrderStatusPaid, page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(rows); !slices.Equal(got, []int64{14}) || total != 3 {
		t.Errorf("got %v and %d, want [14] and 3", got, total)
	}
}

// The generated function refuses it by itself. It was a memory fault, and on
// Windows some new processors have no room for one on a test's small stack: it
// ended the whole run, with nothing to recover (#35).
func TestListingNilSourcePanics(t *testing.T) {
	defer func() {
		if r := recover(); r != "models: ListShopPageView: src is nil" {
			t.Errorf("panic %v", r)
		}
	}()
	var q shop.Queries // never reaches the database
	_, _, _ = q.ListShopPageView(t.Context(), nil)
}

func filter(column string, op listing.Op, value any) listing.Filter {
	return listing.Filter{Column: column, Op: op, Value: value}
}

func ids(rows []shop.ShopOrderListView) []int64 {
	var out []int64
	for _, r := range rows {
		out = append(out, r.ID)
	}
	return out
}

func TestListings(t *testing.T) {
	db := &counting{DBTX: queries(t)}
	q := shop.New(db)
	byID := []listing.Sort{{Column: "id"}}
	for _, c := range []struct {
		name    string
		lq      listing.Query
		ids     []int64
		total   int64
		counted bool
	}{
		{"everything", listing.Query{Sort: byID}, []int64{10, 11, 12, 13, 14}, 5, false},
		{"enum filter, sqlc's type", listing.Query{Filters: []listing.Filter{filter("status", listing.Eq, shop.OrderStatusPaid)}, Sort: byID}, []int64{10, 12, 14}, 3, false},
		{"enum filter, a string", listing.Query{Filters: []listing.Filter{filter("status", listing.Ne, "paid")}, Sort: byID}, []int64{11, 13}, 2, false},
		{"every comparison", listing.Query{Filters: []listing.Filter{
			filter("id", listing.Gt, 10), filter("id", listing.Ge, 11), filter("id", listing.Lt, 14), filter("id", listing.Le, 13),
		}, Sort: byID}, []int64{11, 12, 13}, 3, false},
		{"search, case and type ignored", listing.Query{Search: "PAY", SearchIn: []string{"payment", "email"}, Sort: byID}, []int64{10, 13}, 2, false},
		{"search escapes % and _", listing.Query{Search: "b_50%", SearchIn: []string{"email"}, Sort: byID}, []int64{12, 13, 14}, 3, false},
		{"a wildcard is literal", listing.Query{Search: "_", SearchIn: []string{"order"}, Sort: byID}, nil, 0, false},
		{"search and a filter", listing.Query{
			Search: "r-1", SearchIn: []string{"email", "order"},
			Filters: []listing.Filter{filter("status", listing.Eq, "paid")}, Sort: byID,
		}, []int64{10, 12, 14}, 3, false},
		{"sort by a keyword column, descending", listing.Query{Sort: []listing.Sort{{Column: "order", Desc: true}}}, []int64{14, 13, 12, 11, 10}, 5, false},
		{"first page", listing.Query{Sort: byID, Limit: 2}, []int64{10, 11}, 5, true},
		{"middle page", listing.Query{Sort: byID, Limit: 2, Offset: 2}, []int64{12, 13}, 5, true},
		{"short last page", listing.Query{Sort: byID, Limit: 2, Offset: 4}, []int64{14}, 5, false},
		{"full last page", listing.Query{Sort: byID, Limit: 2, Offset: 3}, []int64{13, 14}, 5, true},
		{"one page that fits exactly", listing.Query{Sort: byID, Limit: 5}, []int64{10, 11, 12, 13, 14}, 5, true},
		{"past the end", listing.Query{Sort: byID, Limit: 2, Offset: 10}, nil, 5, true},
		{"offset without a limit", listing.Query{Sort: byID, Offset: 3}, []int64{13, 14}, 5, false},
		{"offset past the end without a limit", listing.Query{Sort: byID, Offset: 10}, nil, 5, true},
		{"no match with a limit", listing.Query{Filters: []listing.Filter{filter("id", listing.Gt, 99)}, Limit: 2}, nil, 0, false},
		// A6: NoTotal runs no count, and the total is -1 even when the rows
		// would have told it.
		{"no total, a page that would count", listing.Query{Sort: byID, Limit: 2, NoTotal: true}, []int64{10, 11}, -1, false},
		{"no total, the whole listing", listing.Query{Sort: byID, NoTotal: true}, []int64{10, 11, 12, 13, 14}, -1, false},
		{"no total, a short last page", listing.Query{Sort: byID, Limit: 2, Offset: 4, NoTotal: true}, []int64{14}, -1, false},
		{"no total, past the end", listing.Query{Sort: byID, Limit: 2, Offset: 10, NoTotal: true}, nil, -1, false},
		{"no total, no match", listing.Query{Filters: []listing.Filter{filter("id", listing.Gt, 99)}, Limit: 2, NoTotal: true}, nil, -1, false},
		{"no total, a search and a filter", listing.Query{
			Search: "r-1", SearchIn: []string{"email", "order"},
			Filters: []listing.Filter{filter("status", listing.Eq, "paid")}, Sort: byID, Limit: 2, NoTotal: true,
		}, []int64{10, 12}, -1, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			db.counts = 0
			rows, total, err := q.ListShopOrderListView(t.Context(), c.lq)
			if err != nil {
				t.Fatal(err)
			}
			if got := ids(rows); !slices.Equal(got, c.ids) {
				t.Errorf("ids %v, want %v", got, c.ids)
			}
			if total != c.total {
				t.Errorf("total %d, want %d", total, c.total)
			}
			if counted := db.counts > 0; counted != c.counted {
				t.Errorf("counted %v, want %v", counted, c.counted)
			}
		})
	}
}

// TestListingTotalFloor: rows deleted between the page and the count don't
// make the total smaller than the rows already returned.
func TestListingTotalFloor(t *testing.T) {
	conn := queries(t)
	db := &counting{DBTX: conn, before: func() {
		if _, err := conn.Exec(context.Background(), "DELETE FROM shop_order WHERE id >= 11"); err != nil {
			t.Error(err)
		}
	}}
	rows, total, err := shop.New(db).ListShopOrderListView(t.Context(),
		listing.Query{Sort: []listing.Sort{{Column: "id"}}, Limit: 2, Offset: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(rows); !slices.Equal(got, []int64{12, 13}) || total != 4 {
		t.Errorf("got %v and %d, want [12 13] and 4", got, total)
	}
}

func TestListingFields(t *testing.T) {
	q := shop.New(queries(t))
	rows, _, err := q.ListShopOrderListView(t.Context(), listing.Query{
		Filters: []listing.Filter{filter("id", listing.Le, 11)}, Sort: []listing.Sort{{Column: "id"}}})
	if err != nil {
		t.Fatal(err)
	}
	want := []shop.ShopOrderListView{
		{ID: 10, Status: shop.OrderStatusPaid, Payment: shop.NullPaymentMethod{PaymentMethod: shop.PaymentMethodPayPal, Valid: true}, Email: "ann@example.com", Order: "r-10"},
		{ID: 11, Status: shop.OrderStatusPending, Email: "ann@example.com", Order: "r-11"},
	}
	if !slices.Equal(rows, want) {
		t.Errorf("got %+v, want %+v", rows, want)
	}
	pages, total, err := q.ListShopPageView(t.Context(), listing.Query{Sort: []listing.Sort{{Column: "seen_at", Desc: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(pages) != 2 || pages[0].Path != "/orders" ||
		!pages[0].SeenAt.Time.Equal(time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("got %+v, %d", pages, total)
	}
}

// registered is queries with every enum's array registered on each
// connection, as an app's pool has it: pgx scans no []OrderStatus without.
func registered(t *testing.T) *pgxpool.Pool {
	t.Helper()
	cfg := queries(t).Config()
	cfg.AfterConnect = shop.RegisterTypes
	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestListingHas: a filter on an array column keeps the rows whose array
// holds the value (A12). Customer 3 has no order: empty order_ids and refs,
// null statuses.
func TestListingHas(t *testing.T) {
	db := &counting{DBTX: registered(t)}
	q := shop.New(db)
	c := shop.ShopCustomerListViewColumns
	byID := []listing.Sort{{Column: c.ID.Name}}
	has := func(column string, v any) []listing.Filter { return []listing.Filter{filter(column, listing.Has, v)} }
	for _, tc := range []struct {
		name    string
		lq      listing.Query
		ids     []int64
		total   int64
		counted bool
	}{
		{"no filter", listing.Query{Sort: byID}, []int64{1, 2, 3}, 3, false},
		{"integers", listing.Query{Filters: has(c.OrderIds.Name, int64(12)), Sort: byID}, []int64{2}, 1, false},
		{"integers, an int", listing.Query{Filters: has(c.OrderIds.Name, 10), Sort: byID}, []int64{1}, 1, false},
		{"text", listing.Query{Filters: has(c.Refs.Name, "r-11"), Sort: byID}, []int64{1}, 1, false},
		{"text, a whole value only", listing.Query{Filters: has(c.Refs.Name, "r-1"), Sort: byID}, nil, 0, false},
		{"an enum, sqlc's type", listing.Query{Filters: has(c.Statuses.Name, shop.OrderStatusPending), Sort: byID}, []int64{1}, 1, false},
		{"an enum, a string", listing.Query{Filters: has(c.Statuses.Name, "shipped"), Sort: byID}, []int64{2}, 1, false},
		{"a value of several rows, a page", listing.Query{Filters: has(c.Statuses.Name, "paid"), Sort: byID, Limit: 1, Offset: 0}, []int64{1}, 2, true},
		{"its next page", listing.Query{Filters: has(c.Statuses.Name, "paid"), Sort: byID, Limit: 1, Offset: 1}, []int64{2}, 2, true},
		{"with another filter", listing.Query{Filters: append(has(c.Statuses.Name, "paid"), filter(c.ID.Name, listing.Gt, 1)), Sort: byID}, []int64{2}, 1, false},
		{"a value no row has", listing.Query{Filters: has(c.OrderIds.Name, 99), Sort: byID}, nil, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db.counts = 0
			rows, total, err := q.ListShopCustomerListView(t.Context(), tc.lq)
			if err != nil {
				t.Fatal(err)
			}
			var got []int64
			for _, r := range rows {
				got = append(got, r.ID)
			}
			if !slices.Equal(got, tc.ids) || total != tc.total || (db.counts > 0) != tc.counted {
				t.Errorf("ids %v, total %d, %d counts; want %v, %d, counted %v", got, total, db.counts, tc.ids, tc.total, tc.counted)
			}
		})
	}
	// The rows' own values, read through the column set.
	rows, _, err := q.ListShopCustomerListView(t.Context(), listing.Query{Sort: byID})
	if err != nil {
		t.Fatal(err)
	}
	if v := c.Statuses.Get(rows[0]); len(v.Many) != 2 || v.Many[0].Enum != shop.OrderStatusPaid || v.Many[1].Enum != shop.OrderStatusPending {
		t.Errorf("customer 1's statuses %+v", v)
	}
	if ids, statuses := c.OrderIds.Get(rows[2]), c.Statuses.Get(rows[2]); ids.Null || len(ids.Many) != 0 || !statuses.Null {
		t.Errorf("customer 3: order_ids %+v, statuses %+v, want none and null", ids, statuses)
	}
}

// Has on a wrong column or with a wrong value is an error, as the other
// comparisons' are: never rows.
func TestListingHasErrors(t *testing.T) {
	q := shop.New(registered(t))
	c := shop.ShopCustomerListViewColumns
	for _, tc := range []struct {
		name string
		f    listing.Filter
		bad  bool // refused before PostgreSQL
	}{
		{"nil", filter(c.Refs.Name, listing.Has, nil), true},
		{"a column of one value", filter(c.Email.Name, listing.Has, "ann@example.com"), false},
		{"a value the enum doesn't have", filter(c.Statuses.Name, listing.Has, "bogus"), false},
		{"text for integers", filter(c.OrderIds.Name, listing.Has, "ten"), false},
		{"several values", filter(c.Refs.Name, listing.Has, []string{"r-10"}), false},
	} {
		rows, _, err := q.ListShopCustomerListView(t.Context(), listing.Query{Filters: []listing.Filter{tc.f}})
		if err == nil || rows != nil || errors.Is(err, listing.ErrQuery) != tc.bad {
			t.Errorf("%s: %d rows, err = %v, ErrQuery wanted %v", tc.name, len(rows), err, tc.bad)
		}
	}
}

func TestListingErrors(t *testing.T) {
	q := shop.New(queries(t))
	_, _, err := q.ListShopOrderListView(t.Context(), listing.Query{Sort: []listing.Sort{{Column: "id; DROP TABLE shop_order"}}})
	if !errors.Is(err, listing.ErrQuery) {
		t.Errorf("unknown column: err = %v, want ErrQuery", err)
	}
	_, _, err = q.ListShopOrderListView(t.Context(), listing.Query{Filters: []listing.Filter{filter("status", listing.Eq, "bogus")}})
	if err == nil || errors.Is(err, listing.ErrQuery) {
		t.Errorf("bad enum value: err = %v, want PostgreSQL's", err)
	}
}
