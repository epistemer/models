package main

import (
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/examples/shop/db"
	"github.com/epistemer/models/examples/shop/models"
	"github.com/epistemer/models/migrate"
	"github.com/epistemer/models/migrate/migratetest"
)

// The tests that need PostgreSQL skip without MODELS_TEST_DATABASE_URL.
var url = os.Getenv("MODELS_TEST_DATABASE_URL")

// TestMigrations: every down undoes its up, and they apply again.
func TestMigrations(t *testing.T) { migratetest.RoundTrip(t, url, db.Migrations()) }

// TestSeedOnce: the demo seed runs once, however often the app starts.
func TestSeedOnce(t *testing.T) {
	pool := migratetest.Pool(t, url, db.Migrations())
	ctx := t.Context()
	m, err := migrate.New(ctx, pool, db.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	for range 2 {
		if err := m.Seed(ctx, demo); err != nil {
			t.Fatal(err)
		}
	}
	orders, err := models.New(pool).ListOrders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(orders) != 3 {
		t.Errorf("%d orders, want the seed's 3", len(orders))
	}
}

// TestCustomersWith: a filter on an array column keeps the customers whose
// orders hold the status, and no other. A customer with no order holds none.
func TestCustomersWith(t *testing.T) {
	migrated := migratetest.Pool(t, url, db.Migrations())
	ctx := t.Context()
	// The app's own pool, whose connections know the enum's array.
	cfg := migrated.Config()
	cfg.AfterConnect = models.RegisterTypes
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return demo.Run(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	q := models.New(pool)
	if err := q.AddCustomer(ctx, models.AddCustomerParams{ID: 2, Email: "bob@example.com", FullName: "Bob"}); err != nil {
		t.Fatal(err)
	}
	for status, want := range map[models.OrderStatus]int64{models.OrderStatusPaid: 1, models.OrderStatusPending: 1, models.OrderStatusShipped: 0} {
		customers, total, err := customersWith(ctx, q, status)
		if err != nil {
			t.Fatal(err)
		}
		if total != want || int64(len(customers)) != want || want == 1 && customers[0].FullName != "Ann" {
			t.Errorf("%s: %d of %v, want %d", status, total, customers, want)
		}
	}
}
