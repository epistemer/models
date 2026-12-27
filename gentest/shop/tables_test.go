package shop_test

import (
	"os"
	"testing"

	"github.com/epistemer/models/gentest/shop"
	"github.com/epistemer/models/migrate/migratetest"
	names "github.com/epistemer/models/table"
)

// TestTables: the generated names are those of the migrated database.
func TestTables(t *testing.T) {
	pool := migratetest.Pool(t, os.Getenv("MODELS_TEST_DATABASE_URL"), os.DirFS("../../testdata/shop/migrations"))
	for _, n := range []names.Name{shop.ShopOrderTable, shop.ShopOrderLineTable, shop.AuditLogTable, shop.ShopOrderSummaryTable} {
		var there bool
		if err := pool.QueryRow(t.Context(), "SELECT to_regclass($1) IS NOT NULL", n.String()).Scan(&there); err != nil || !there {
			t.Errorf("%s isn't in the database: %v", n, err)
		}
	}
}
