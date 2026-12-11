package main

import (
	"os"
	"testing"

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
