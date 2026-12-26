package migrate_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/migrate"
)

// url is the server the tests use; they skip without it. CI sets it on
// Linux.
var url = os.Getenv("MODELS_TEST_DATABASE_URL")

func files(t *testing.T, dir string) fs.FS {
	t.Helper()
	f, err := fs.Sub(os.DirFS("testdata"), dir)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// empty returns a pool on a new, empty database, dropped at cleanup.
func empty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if url == "" {
		t.Skip("MODELS_TEST_DATABASE_URL isn't set")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	b := make([]byte, 6)
	rand.Read(b)
	name := "migrate_test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), url)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close(context.Background())
		c.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	cfg.MaxConns = 10 // each Migrator holds one
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func migrator(t *testing.T, pool *pgxpool.Pool, dir string) *migrate.Migrator {
	t.Helper()
	m, err := migrate.New(t.Context(), pool, files(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

func status(t *testing.T, m *migrate.Migrator) migrate.Status {
	t.Helper()
	s, err := m.Status(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func exists(t *testing.T, pool *pgxpool.Pool, rel string) bool {
	t.Helper()
	var ok bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass($1) IS NOT NULL", rel).Scan(&ok); err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestUpToAndStatus(t *testing.T) {
	pool := empty(t)
	m := migrator(t, pool, "ok")
	if !exists(t, pool, "schema_migrations") {
		t.Error("New didn't create schema_migrations")
	}
	if s := status(t, m); s != (migrate.Status{Latest: 2}) || s.Current() {
		t.Errorf("before Up: %+v", s)
	}
	ctx := t.Context()
	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if s := status(t, m); !s.Current() || s.Version != 2 {
		t.Errorf("after Up: %+v", s)
	}
	if err := m.Up(ctx); err != nil {
		t.Errorf("Up with nothing to apply: %v", err)
	}
	if err := m.To(ctx, 1); err != nil || status(t, m).Version != 1 || exists(t, pool, "tag") {
		t.Errorf("To(1): %v, %+v", err, status(t, m))
	}
	if err := m.To(ctx, 3); err == nil {
		t.Error("To(3) past the files: no error")
	}
	if err := m.To(ctx, 0); err != nil || status(t, m).Version != 0 || exists(t, pool, "item") {
		t.Errorf("To(0): %v, %+v", err, status(t, m))
	}
	if err := m.To(ctx, 0); err != nil {
		t.Errorf("To(0) on an empty database: %v", err)
	}
	if err := m.To(ctx, 2); err != nil || !status(t, m).Current() {
		t.Errorf("To(2): %v", err)
	}
	// The pool outlives the Migrator.
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pool.Ping(ctx); err != nil {
		t.Errorf("the pool after Close: %v", err)
	}
}

func TestNoFiles(t *testing.T) {
	pool := empty(t)
	m, err := migrate.New(t.Context(), pool, fstest.MapFS{})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.Up(t.Context()); err != nil {
		t.Errorf("Up without files: %v", err)
	}
	if s := status(t, m); !s.Current() || s.Latest != 0 {
		t.Errorf("%+v", s)
	}
}

func TestDirtyAndForce(t *testing.T) {
	pool := empty(t)
	m := migrator(t, pool, "failing")
	ctx := t.Context()
	if err := m.Up(ctx); err == nil {
		t.Fatal("Up through a failing file: no error")
	}
	if s := status(t, m); s.Version != 2 || !s.Dirty {
		t.Errorf("after the failure: %+v", s)
	}
	if exists(t, pool, "half") {
		t.Error("the failing file's first statement stayed: a file should be atomic")
	}
	for _, call := range []func() error{
		func() error { return m.Up(ctx) },
		func() error { return m.To(ctx, 1) },
		func() error { return m.To(ctx, 0) },
	} {
		err := call()
		if !errors.Is(err, migrate.ErrDirty) || !strings.Contains(err.Error(), "version 2") {
			t.Errorf("on a dirty database: %v", err)
		}
	}
	if err := m.Seed(ctx, migrate.Seed{Name: "x", Run: func(context.Context, pgx.Tx) error { return nil }}); !errors.Is(err, migrate.ErrNotCurrent) {
		t.Errorf("Seed on a dirty database: %v", err)
	}
	if err := m.Force(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if s := status(t, m); s.Version != 1 || s.Dirty {
		t.Errorf("after Force(1): %+v", s)
	}
	if err := m.Force(ctx, 0); err != nil || status(t, m).Version != 0 {
		t.Errorf("Force(0): %v, %+v", err, status(t, m))
	}
}

func TestAhead(t *testing.T) {
	pool := empty(t)
	if err := migrator(t, pool, "ok").Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	older, err := fs.Sub(os.DirFS("testdata"), "ok")
	if err != nil {
		t.Fatal(err)
	}
	one := fstest.MapFS{}
	for _, n := range []string{"000001_kinds.up.sql", "000001_kinds.down.sql"} {
		b, _ := fs.ReadFile(older, n)
		one[n] = &fstest.MapFile{Data: b}
	}
	m, err := migrate.New(t.Context(), pool, one)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if s := status(t, m); s.Version != 2 || s.Latest != 1 || s.Current() {
		t.Errorf("an older binary: %+v", s)
	}
	for _, err := range []error{m.Up(t.Context()), m.To(t.Context(), 1)} {
		if !errors.Is(err, migrate.ErrAhead) || !strings.Contains(err.Error(), "version 2") {
			t.Errorf("an older binary: %v", err)
		}
	}
}

func TestCancelStopsAfterTheMigrationInProgress(t *testing.T) {
	pool := empty(t)
	m := migrator(t, pool, "slow")
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(200*time.Millisecond, cancel)
	if err := m.Up(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Up cancelled: %v, want the context's error", err)
	}
	if s := status(t, m); s.Version != 1 || s.Dirty {
		t.Errorf("after the stop: %+v, want version 1, clean", s)
	}
	wantHistory(t, m, "1 first up")
	// The Migrator still works after a stop.
	if err := m.Up(t.Context()); err != nil || !status(t, m).Current() {
		t.Errorf("Up after a stop: %v, %+v", err, status(t, m))
	}
	done, stop := context.WithCancel(t.Context())
	stop()
	if err := m.To(done, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled context: %v", err)
	}
}

func seed(name string, ran *[]string, err error) migrate.Seed {
	return migrate.Seed{Name: name, Run: func(ctx context.Context, tx pgx.Tx) error {
		*ran = append(*ran, name)
		if _, e := tx.Exec(ctx, "INSERT INTO item VALUES ((SELECT count(*) + 1 FROM item), 'talk', $1)", name); e != nil {
			return e
		}
		return err
	}}
}

func titles(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), "SELECT title FROM item ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	ts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return ts
}

func TestSeeds(t *testing.T) {
	pool := empty(t)
	m := migrator(t, pool, "ok")
	ctx := t.Context()
	var ran []string
	if err := m.Seed(ctx, seed("a", &ran, nil)); !errors.Is(err, migrate.ErrNotCurrent) {
		t.Errorf("Seed before Up: %v", err)
	}
	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Seed(ctx, seed("a", &ran, nil), seed("b", &ran, nil)); err != nil {
		t.Fatal(err)
	}
	if err := m.Seed(ctx, seed("a", &ran, nil), seed("b", &ran, nil), seed("c", &ran, nil)); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(ran, ","); got != "a,b,c" {
		t.Errorf("ran %s, want each seed once", got)
	}

	// A failing seed rolls back and isn't recorded; the ones before stay.
	ran = nil
	boom := errors.New("boom")
	err := m.Seed(ctx, seed("d", &ran, nil), seed("e", &ran, boom), seed("f", &ran, nil))
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), `"e"`) {
		t.Errorf("a failing seed: %v", err)
	}
	if got := strings.Join(titles(t, pool), ","); got != "a,b,c,d" {
		t.Errorf("rows %s, want a,b,c,d", got)
	}
	ran = nil
	if err := m.Seed(ctx, seed("e", &ran, nil)); err != nil || len(ran) != 1 {
		t.Errorf("the failed seed again: %v, ran %v", err, ran)
	}

	// Refused before anything runs.
	ran = nil
	for _, bad := range [][]migrate.Seed{
		{seed("g", &ran, nil), {Name: "", Run: seed("x", &ran, nil).Run}},
		{seed("g", &ran, nil), seed("g", &ran, nil)},
		{seed("g", &ran, nil), {Name: "h"}},
	} {
		if err := m.Seed(ctx, bad...); err == nil {
			t.Errorf("%d seeds refused without an error", len(bad))
		}
	}
	if len(ran) != 0 {
		t.Errorf("a refused call ran %v", ran)
	}

	// To(0) forgets the seeds with the rows; Up and Seed run them again.
	if err := m.To(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	ran = nil
	if err := m.Seed(ctx, seed("a", &ran, nil)); err != nil || len(ran) != 1 {
		t.Errorf("a seed after To(0): %v, ran %v", err, ran)
	}
	// A partial To keeps the record.
	if err := m.To(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	ran = nil
	if err := m.Seed(ctx, seed("a", &ran, nil)); err != nil || len(ran) != 0 {
		t.Errorf("a seed after a partial To: %v, ran %v", err, ran)
	}
}

func TestSeedsRace(t *testing.T) {
	pool := empty(t)
	if err := migrator(t, pool, "ok").Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	runs := 0
	slow := migrate.Seed{Name: "once", Run: func(ctx context.Context, tx pgx.Tx) error {
		mu.Lock()
		runs++
		mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		_, err := tx.Exec(ctx, "INSERT INTO item VALUES (1, 'talk', 'once')")
		return err
	}}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		// Each runner is a replica with a pool of its own.
		own, err := pgxpool.NewWithConfig(t.Context(), pool.Config())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(own.Close)
		m := migrator(t, own, "ok")
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = m.Seed(t.Context(), slow)
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	if runs != 1 {
		t.Errorf("four runners ran the seed %d times, want once", runs)
	}
}

// Two replicas start together: both migrate, seed and undo without an error.
func TestReplicas(t *testing.T) {
	pool := empty(t)
	own := func() *migrate.Migrator {
		p, err := pgxpool.NewWithConfig(t.Context(), pool.Config())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		return migrator(t, p, "slow")
	}
	a, b := own(), own()
	together := func(name string, call func(m *migrate.Migrator) error) {
		t.Helper()
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i, m := range []*migrate.Migrator{a, b} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				time.Sleep(time.Duration(i) * 200 * time.Millisecond)
				errs[i] = call(m)
			}()
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Errorf("%s, replica %d: %v", name, i, err)
			}
		}
	}
	noop := migrate.Seed{Name: "noop", Run: func(context.Context, pgx.Tx) error { return nil }}
	together("Up", func(m *migrate.Migrator) error { return m.Up(t.Context()) })
	together("Up and Seed", func(m *migrate.Migrator) error {
		if err := m.Up(t.Context()); err != nil {
			return err
		}
		return m.Seed(t.Context(), noop)
	})
	together("To(0)", func(m *migrate.Migrator) error { return m.To(t.Context(), 0) })
	together("Up again", func(m *migrate.Migrator) error { return m.Up(t.Context()) })
	if s := status(t, a); !s.Current() {
		t.Errorf("after both: %+v", s)
	}
}

// A8: Ended learns how each seed's transaction ended, after it ended, and
// before the next seed begins.
func TestSeedsEnded(t *testing.T) {
	pool := empty(t)
	m := migrator(t, pool, "ok")
	ctx := t.Context()
	if err := m.Up(ctx); err != nil {
		t.Fatal(err)
	}
	var events []string
	visible := func(title string) bool {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM item WHERE title = $1", title).Scan(&n); err != nil {
			t.Error(err)
		}
		return n > 0
	}
	step := func(name string, err error) migrate.Seed {
		var ran []string
		s := seed(name, &ran, err)
		run := s.Run
		s.Run = func(ctx context.Context, tx pgx.Tx) error {
			events = append(events, "run "+name)
			return run(ctx, tx)
		}
		s.Ended = func(_ context.Context, committed bool) {
			// The transaction has ended: another connection sees its row
			// only when it committed.
			events = append(events, fmt.Sprintf("ended %s %v %v", name, committed, visible(name)))
		}
		return s
	}

	boom := errors.New("boom")
	err := m.Seed(ctx, step("a", nil), step("b", nil), step("c", boom), step("d", nil))
	if !errors.Is(err, boom) {
		t.Fatalf("a failing seed: %v", err)
	}
	want := "run a,ended a true true,run b,ended b true true,run c,ended c false false"
	if got := strings.Join(events, ","); got != want {
		t.Errorf("events\n got %s\nwant %s", got, want)
	}

	// A seed already recorded isn't run, and Ended isn't called.
	events = nil
	if err := m.Seed(ctx, step("a", nil), step("c", nil)); err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Join(events, ","), "run c,ended c true true"; got != want {
		t.Errorf("events after a retry: %s, want %s", got, want)
	}

	// A failing commit: Run succeeds, the commit doesn't, and the seed stays
	// unrecorded.
	events = nil
	late := migrate.Seed{Name: "late",
		Run: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `CREATE TABLE late (x int UNIQUE DEFERRABLE INITIALLY DEFERRED);
				INSERT INTO late VALUES (1), (1)`)
			return err
		},
		Ended: func(_ context.Context, committed bool) {
			events = append(events, fmt.Sprintf("ended late %v", committed))
		},
	}
	if err := m.Seed(ctx, late); err == nil || !strings.Contains(err.Error(), `"late"`) {
		t.Errorf("a failing commit: %v", err)
	}
	if got := strings.Join(events, ","); got != "ended late false" {
		t.Errorf("events after a failing commit: %s", got)
	}
	var recorded bool
	if err := pool.QueryRow(ctx, "SELECT EXISTS (SELECT FROM schema_seeds WHERE name = 'late')").Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded || exists(t, pool, "late") {
		t.Error("a seed whose commit failed left its record or its table")
	}
}

// A context cancelled once Run has returned doesn't lose the seed or tell
// Ended it rolled back: the commit can't be cancelled (review of
// 2026-12-14).
func TestSeedCommitOutlivesItsContext(t *testing.T) {
	pool := empty(t)
	m := migrator(t, pool, "ok")
	if err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var ended []bool
	s := migrate.Seed{Name: "cancelled",
		Run: func(ctx context.Context, tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "INSERT INTO item (id, kind, title) VALUES (99, 'talk', 'cancelled')")
			cancel() // the caller gives up as Run returns
			return err
		},
		Ended: func(_ context.Context, committed bool) { ended = append(ended, committed) },
	}
	err := m.Seed(ctx, s)
	var recorded bool
	if err := pool.QueryRow(t.Context(), "SELECT EXISTS (SELECT FROM schema_seeds WHERE name = 'cancelled')").Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if len(ended) != 1 || ended[0] != recorded {
		t.Fatalf("Ended %v, but the seed is recorded: %v (Seed: %v)", ended, recorded, err)
	}
	if !recorded || err != nil {
		t.Errorf("Seed = %v, recorded %v; want the seed committed", err, recorded)
	}
}
