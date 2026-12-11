package shop_test

import (
	"os"
	"testing"

	"github.com/epistemer/models/migrate/migratetest"
)

// The shop fixture's migrations undo cleanly: every down leaves nothing
// behind, and they apply again (models' interface §4.9).
func TestMigrationsRoundTrip(t *testing.T) {
	migratetest.RoundTrip(t, os.Getenv("MODELS_TEST_DATABASE_URL"), os.DirFS("../../testdata/shop/migrations"))
}
