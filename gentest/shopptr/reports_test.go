package shopptr_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/gentest/shopptr"
)

// A report's getters over sqlc's pointers and overrides (A10, as A5's for
// a view): set, and null as a nil pointer.
func TestReportColumns(t *testing.T) {
	c := shopptr.KindsReportColumns
	day := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	at := day.Add(9 * time.Hour)
	full := shopptr.KindsReportRow{
		Day: day, Name: "Bear", Note: ptr("soft"), Ref: ptr(uuid.MustParse("123e4567-e89b-12d3-a456-426614174000")),
		State: shopptr.NullOrderStatus{OrderStatus: shopptr.OrderStatusPaid, Valid: true},
		Price: ptr(decimal.RequireFromString("123.45")), Active: ptr(true), At: &at, Seen: &at,
		Lines: 2, Units: 6, Ids: decimal.NewFromInt(3), Total: decimal.RequireFromString("246.9"),
		ShopPaid: decimal.RequireFromString("246.9"), Score: 9.25,
	}
	for _, tc := range []struct {
		col column.Column[shopptr.KindsReportRow]
		ok  func(column.Value) bool
	}{
		{c.Day, func(v column.Value) bool { return v.Time.Equal(day) }},
		{c.Name, func(v column.Value) bool { return v.Text == "Bear" }},
		{c.Note, func(v column.Value) bool { return v.Text == "soft" }},
		{c.Ref, func(v column.Value) bool { return v.Text == "123e4567-e89b-12d3-a456-426614174000" }},
		{c.State, func(v column.Value) bool { return v.Enum != nil && v.Enum.Value() == "paid" }},
		{c.Price, func(v column.Value) bool { return v.Num == 123.45 && v.Text == "123.45" }},
		{c.Active, func(v column.Value) bool { return v.Bool }},
		{c.At, func(v column.Value) bool { return v.Time.Equal(at) }},
		{c.Seen, func(v column.Value) bool { return v.Time.Equal(at) }},
		{c.Lines, func(v column.Value) bool { return v.Int == 2 }},
		{c.Units, func(v column.Value) bool { return v.Int == 6 }},
		{c.Ids, func(v column.Value) bool { return v.Text == "3" }},
		{c.Total, func(v column.Value) bool { return v.Text == "246.9" }},
		{c.ShopPaid, func(v column.Value) bool { return v.Text == "246.9" }},
		{c.Score, func(v column.Value) bool { return v.Num == 9.25 }},
	} {
		if v := tc.col.Get(full); v.Null || !tc.ok(v) {
			t.Errorf("%s: %+v", tc.col.Name, v)
		}
	}
	for _, col := range []column.Column[shopptr.KindsReportRow]{c.Note, c.Ref, c.State, c.Price, c.Active, c.At, c.Seen} {
		if !col.Get(shopptr.KindsReportRow{}).Null {
			t.Errorf("%s of an empty row isn't null", col.Name)
		}
	}
}

// sqlc takes every cast for NOT NULL, so with a decimal override a sum that
// is null has no field that can hold it, and the query fails: coalesce it
// (interface §7).
func TestReportNullSumWithOverride(t *testing.T) {
	pool := connect(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, `INSERT INTO shop_kinds_view (id, name, small, score, price, day) VALUES
	    (1, 'Bear', 3, 9.25, 0.10, '2026-11-22'), (2, 'Owl', -1, -0.5, NULL, '2026-11-23')`); err != nil {
		t.Fatal(err)
	}
	q := shopptr.New(pool)
	day := time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC)
	rows, err := q.KindsReport(ctx, shopptr.KindsReportParams{FirstDay: day, LastDay: day})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || shopptr.KindsReportColumns.Total.Get(rows[0]).Text != "0.1" {
		t.Errorf("rows: %+v", rows)
	}
	_, err = q.KindsReport(ctx, shopptr.KindsReportParams{FirstDay: day, LastDay: day.AddDate(0, 0, 1)})
	if err == nil || !strings.Contains(err.Error(), "total") {
		t.Errorf("a null sum: err = %v, want a scan error naming total", err)
	}
}
