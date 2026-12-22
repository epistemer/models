package shop_test

import (
	"math/big"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/gentest/shop"
)

func date(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

// Every kind's getter in a report's column set (interface §4.3, A10): set,
// null, and the label a view of that name would have.
func TestReportColumns(t *testing.T) {
	c := shop.KindsReportColumns
	at := time.Date(2026, 11, 22, 9, 30, 0, 0, time.UTC)
	full := shop.KindsReportRow{
		Day: pgtype.Date{Time: date(2026, 11, 22), Valid: true}, Name: "Bear", Note: pgtype.Text{String: "soft", Valid: true},
		Ref:   pgtype.UUID{Bytes: [16]byte{0x12, 0x3e, 0x45, 0x67, 0xe8, 0x9b, 0x12, 0xd3, 0xa4, 0x56, 0x42, 0x66, 0x14, 0x17, 0x40, 0x00}, Valid: true},
		State: shop.NullOrderStatus{OrderStatus: shop.OrderStatusPaid, Valid: true},
		Price: pgtype.Numeric{Int: big.NewInt(12345), Exp: -2, Valid: true}, Active: pgtype.Bool{Bool: true, Valid: true},
		At: pgtype.Timestamp{Time: at, Valid: true}, Seen: pgtype.Timestamptz{Time: at, Valid: true},
		Lines: 2, Units: 6, Ids: pgtype.Numeric{Int: big.NewInt(3), Valid: true},
		Total: pgtype.Numeric{Int: big.NewInt(24690), Exp: -2, Valid: true}, ShopPaid: pgtype.Numeric{Int: big.NewInt(24690), Exp: -2, Valid: true},
		Score: 9.25,
	}
	for _, tc := range []struct {
		col  column.Column[shop.KindsReportRow]
		name string
		kind column.Kind
		key  string
		ok   func(column.Value) bool
	}{
		{c.Day, "day", column.Date, "Day", func(v column.Value) bool { return v.Time.Equal(date(2026, 11, 22)) }},
		{c.Name, "name", column.Text, "Name", func(v column.Value) bool { return v.Text == "Bear" }},
		{c.Note, "note", column.Text, "Note", func(v column.Value) bool { return v.Text == "soft" }},
		{c.Ref, "ref", column.Text, "Ref", func(v column.Value) bool { return v.Text == "123e4567-e89b-12d3-a456-426614174000" }},
		{c.State, "state", column.Enum, "State", func(v column.Value) bool { return v.Enum != nil && v.Enum.Value() == "paid" }},
		{c.Price, "price", column.Number, "Price", func(v column.Value) bool { return v.Num == 123.45 && v.Text == "123.45" }},
		{c.Active, "active", column.Bool, "Active", func(v column.Value) bool { return v.Bool }},
		{c.At, "at", column.Time, "At", func(v column.Value) bool { return v.Time.Equal(at) }},
		{c.Seen, "seen", column.Time, "Seen", func(v column.Value) bool { return v.Time.Equal(at) }},
		{c.Lines, "lines", column.Integer, "Lines", func(v column.Value) bool { return v.Int == 2 }},
		{c.Units, "units", column.Integer, "Units", func(v column.Value) bool { return v.Int == 6 }},
		{c.Ids, "ids", column.Number, "Ids", func(v column.Value) bool { return v.Num == 3 && v.Text == "3" }},
		{c.Total, "total", column.Number, "Total", func(v column.Value) bool { return v.Num == 246.9 && v.Text == "246.90" }},
		{c.ShopPaid, "shop_paid", column.Number, "Paid", func(v column.Value) bool { return v.Text == "246.90" }},
		{c.Score, "score", column.Number, "Score", func(v column.Value) bool { return v.Num == 9.25 }},
	} {
		if tc.col.Name != tc.name || tc.col.Kind != tc.kind {
			t.Errorf("%s: name %s, kind %v, want %v", tc.name, tc.col.Name, tc.col.Kind, tc.kind)
		}
		if v := tc.col.Get(full); v.Null || !tc.ok(v) {
			t.Errorf("%s: %+v", tc.name, v)
		}
		if want := "table.kinds_report.KindsReport_" + tc.key; tc.col.Label.K() != want {
			t.Errorf("%s: label %s, want %s", tc.name, tc.col.Label.K(), want)
		}
	}
	for _, col := range []column.Column[shop.KindsReportRow]{c.Note, c.Ref, c.State, c.Price, c.Active, c.At, c.Seen, c.Total} {
		if !col.Get(shop.KindsReportRow{}).Null {
			t.Errorf("%s of an empty row isn't null", col.Name)
		}
	}
	if len(c.State.Options) != 3 || c.State.Options[1].Value() != "paid" {
		t.Errorf("state options %v", c.State.Options)
	}
	if got := shop.L10nKindsReport.T(t.Context()); got != "Kinds Report" {
		t.Errorf("title %q", got)
	}
	if shop.L10n("table.kinds_report.shop_paid") != shop.L10nKindsReport_Paid {
		t.Error("the path of shop_paid isn't its label's")
	}
}

// The rows PostgreSQL gives a report, read through its set: a sum that is
// null, a sum of int8 (numeric in PostgreSQL), and count(*).
func TestReportOnPostgreSQL(t *testing.T) {
	pool := queries(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO shop_kinds_view
	    (id, name, note, small, score, price, day, state) VALUES
	    (9007199254740993, 'Bear', 'soft', 3, 9.25, 0.10, '2026-11-22', 'paid'),
	    (2, 'Bear', 'soft', 4, 0.75, 0.10, '2026-11-22', 'paid'),
	    (3, 'Owl', NULL, -1, -0.5, NULL, '2026-11-23', NULL),
	    (4, 'Late', NULL, 1, 1, 1, '2026-12-01', NULL)`); err != nil {
		t.Fatal(err)
	}
	q := shop.New(pool)
	rows, err := q.KindsReport(t.Context(), shop.KindsReportParams{
		FirstDay: pgtype.Date{Time: date(2026, 11, 1), Valid: true},
		LastDay:  pgtype.Date{Time: date(2026, 11, 30), Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("%d rows, want 2: %+v", len(rows), rows)
	}
	c := shop.KindsReportColumns
	bear, owl := rows[0], rows[1]
	if v := c.Lines.Get(bear); v.Int != 2 {
		t.Errorf("lines: %+v", v)
	}
	if v := c.Units.Get(bear); v.Int != 7 {
		t.Errorf("units: %+v", v)
	}
	if v := c.Ids.Get(bear); v.Text != "9007199254740995" {
		t.Errorf("ids: %+v", v)
	}
	if v := c.Total.Get(bear); v.Text != "0.20" {
		t.Errorf("total: %+v", v)
	}
	if v := c.Score.Get(bear); v.Num != 5 {
		t.Errorf("score: %+v", v)
	}
	if v := c.State.Get(bear); v.Enum != shop.OrderStatusPaid {
		t.Errorf("state: %+v", v)
	}
	if v := c.Total.Get(owl); !v.Null {
		t.Errorf("a sum of nulls: %+v", v)
	}
	if v := c.ShopPaid.Get(owl); v.Null || v.Num != 0 {
		t.Errorf("a coalesced sum of nulls: %+v", v)
	}
	for _, col := range []column.Column[shop.KindsReportRow]{c.Note, c.State, c.Price} {
		if v := col.Get(owl); !v.Null {
			t.Errorf("%s: %+v", col.Name, v)
		}
	}

	// A report of exactly a view's columns has that view's rows.
	orders, err := q.OrderSummaryReport(t.Context(), 13)
	if err != nil {
		t.Fatal(err)
	}
	o := shop.OrderSummaryReportColumns
	if len(orders) != 2 || o.ID.Get(orders[0]).Int != 13 || o.Status.Get(orders[0]).Enum != shop.OrderStatusShipped || o.Lines.Get(orders[0]).Int != 0 {
		t.Errorf("orders: %+v", orders)
	}
}
