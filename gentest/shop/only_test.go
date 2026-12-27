package shop_test

import (
	"database/sql/driver"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/gentest/shop"
	"github.com/epistemer/models/listing"
)

// A listing is narrowed by what the generated columns ask (A14), besides what
// its source does, and the rows, the count and the total go by it.
func TestListingWhere(t *testing.T) {
	db := &counting{DBTX: queries(t)}
	q, c := shop.New(db), shop.ShopOrderListViewColumns
	for _, tc := range []struct {
		name  string
		only  []column.Only[shop.ShopOrderListView]
		lq    listing.Query
		ids   []int64
		total int64
	}{
		{"nothing asked", nil, listing.Query{}, []int64{10, 11, 12, 13, 14}, 5},
		{"an option", []column.Only[shop.ShopOrderListView]{c.Status.Is(shop.OrderStatusPaid)}, listing.Query{}, []int64{10, 12, 14}, 3},
		{"not an option", []column.Only[shop.ShopOrderListView]{c.Status.Not("paid")}, listing.Query{}, []int64{11, 13}, 2},
		{"a range", []column.Only[shop.ShopOrderListView]{c.ID.From(11), c.ID.To(13)}, listing.Query{}, []int64{11, 12, 13}, 3},
		{"up to another", []column.Only[shop.ShopOrderListView]{c.ID.From(11), c.ID.Before(13)}, listing.Query{}, []int64{11, 12}, 2},
		{"besides the source", []column.Only[shop.ShopOrderListView]{c.Status.Is(shop.OrderStatusPaid)},
			listing.Query{Search: "bob", SearchIn: []string{c.Email.Name}, Filters: []listing.Filter{c.ID.From(13).Filter()}}, []int64{14}, 1},
		{"a page of them", []column.Only[shop.ShopOrderListView]{c.Status.Is(shop.OrderStatusPaid)}, listing.Query{Limit: 2}, []int64{10, 12}, 3},
	} {
		tc.lq.Sort = []listing.Sort{{Column: c.ID.Name}}
		rows, total, err := column.Where(q.ListShopOrderListView, tc.only...)(t.Context(), tc.lq)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		var ids []int64
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		if !slices.Equal(ids, tc.ids) || total != tc.total {
			t.Errorf("%s: %v of %d, want %v of %d", tc.name, ids, total, tc.ids, tc.total)
		}
	}
}

// A row is found by the value of each of its fields, as sqlc gives it, and
// PostgreSQL takes each as the column's own type.
func TestListingWhereOfEachKind(t *testing.T) {
	pool := registered(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO shop_kinds_view (id, name, note, ref, small, medium, ratio, score, price, active, day, at, seen, state, tags, sizes)
		VALUES (1, 'bear', 'soft', '123e4567-e89b-12d3-a456-426614174000', 1, 2, 0.5, 1.25, 19.99, true, '2026-12-25', '2026-12-25 10:00', '2026-12-25 10:00Z', 'paid', '{a,b}', '{3,4}'),
			(2, 'duck', null, null, 0, null, null, 0, null, null, '2026-12-24', null, null, null, '{}', '{}')`); err != nil {
		t.Fatal(err)
	}
	q, c := shop.New(pool), shop.ShopKindsViewColumns
	one := func(name string, only column.Only[shop.ShopKindsView]) shop.ShopKindsView {
		t.Helper()
		rows, _, err := column.Where(q.ListShopKindsView, only)(t.Context(), listing.Query{})
		if err != nil || len(rows) != 1 || rows[0].Name != "bear" {
			t.Errorf("%s: %d rows, %v", name, len(rows), err)
			return shop.ShopKindsView{}
		}
		return rows[0]
	}
	bear := one("Name", c.Name.Is("bear"))
	for name, only := range map[string]column.Only[shop.ShopKindsView]{
		"ID": c.ID.Is(bear.ID), "Note": c.Note.Is(bear.Note), "Ref": c.Ref.Is(bear.Ref), "Small": c.Small.Is(bear.Small),
		"Medium": c.Medium.Is(bear.Medium), "Ratio": c.Ratio.Is(bear.Ratio), "Score": c.Score.Is(bear.Score),
		"Price": c.Price.Is(bear.Price), "Active": c.Active.Is(bear.Active), "Day": c.Day.Is(bear.Day), "At": c.At.Is(bear.At),
		"Seen": c.Seen.Is(bear.Seen), "State": c.State.Is(bear.State), "Tags": c.Tags.Has("b"), "Sizes": c.Sizes.Has(4),
		"Ref, in text": c.Ref.Is("123e4567-e89b-12d3-a456-426614174000"), "Price, in digits": c.Price.Is("19.99"),
		"Seen, in Go's type": c.Seen.From(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)), "State, in Go's type": c.State.Is(shop.OrderStatusPaid),
		"Medium, a Go integer": c.Medium.From(2), "Score, a Go number": c.Score.From(1.25),
		"ID, by its address": c.ID.Is(&bear.ID), "Price, whose pointer writes it": c.Price.Is(hundredths(1999)),
		"Day, in Go's type": c.Day.Is(time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)), "At, in Go's type": c.At.Is(time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)),
	} {
		one(name, only)
	}
	if v := fmt.Sprint(c.Price.Is(bear.Price).Value().Text); v != "19.99" {
		t.Errorf("the price's value is %s", v)
	}
}

// hundredths writes itself as a number by its pointer alone; the driver would
// write 1999 for the value.
type hundredths int64

func (h *hundredths) Value() (driver.Value, error) {
	return fmt.Sprintf("%d.%02d", int64(*h)/100, int64(*h)%100), nil
}
