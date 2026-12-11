package migratetest_test

import (
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/epistemer/models/migrate/migratetest"
)

var url = os.Getenv("MODELS_TEST_DATABASE_URL")

func dir(t *testing.T, name string) fs.FS {
	t.Helper()
	f, err := fs.Sub(os.DirFS("../testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestPoolAndFixtures(t *testing.T) {
	pool := migratetest.Pool(t, url, dir(t, "ok"))
	migratetest.Fixtures(t, pool, dir(t, "fixtures"), "*.sql")
	var tags int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM tag JOIN item ON item.id = tag.item_id").Scan(&tags); err != nil {
		t.Fatal(err)
	}
	if tags != 1 {
		t.Errorf("%d tags, want 1", tags)
	}
}

// Tests run in parallel, each in a database of its own; an extension in
// one doesn't reach another.
func TestPoolsAreIsolated(t *testing.T) {
	for i := range 3 {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			migratetest.Pool(t, url, dir(t, "ext"))
		})
	}
}

func TestRoundTrip(t *testing.T) {
	migratetest.RoundTrip(t, url, dir(t, "ok"))
	migratetest.RoundTrip(t, url, dir(t, "ext"))
}

// failure records the message a helper would fail the test with.
type failure struct {
	testing.TB
	msg string
}

func (f *failure) Helper() {}
func (f *failure) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func fails(t *testing.T, run func(tb testing.TB)) string {
	t.Helper()
	f := &failure{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(f)
	}()
	<-done
	return f.msg
}

func TestRoundTripCatchesALeftover(t *testing.T) {
	if url == "" {
		t.Skip("MODELS_TEST_DATABASE_URL isn't set")
	}
	msg := fails(t, func(tb testing.TB) { migratetest.RoundTrip(tb, url, dir(t, "leaky")) })
	if !strings.Contains(msg, "table forgotten") {
		t.Errorf("message %q, want it to name table forgotten", msg)
	}
}

func TestFixturesNeedAMatch(t *testing.T) {
	pool := migratetest.Pool(t, url, dir(t, "ok"))
	msg := fails(t, func(tb testing.TB) { migratetest.Fixtures(tb, pool, dir(t, "fixtures"), "*.json") })
	if !strings.Contains(msg, "no fixture matches") {
		t.Errorf("message %q", msg)
	}
}

func TestSkippedWithoutURL(t *testing.T) {
	t.Run("pool", func(t *testing.T) {
		migratetest.Pool(t, "", dir(t, "ok"))
		t.Error("not skipped")
	})
}
