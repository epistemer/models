package migrate_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/migrate"
)

// numbered are migrations that each make and drop a table of their own, shelf_N.
// Those of broken fail.
func numbered(t *testing.T, pool *pgxpool.Pool, versions []int, broken ...int) *migrate.Migrator {
	t.Helper()
	fsys := fstest.MapFS{}
	for _, v := range versions {
		up := fmt.Sprintf("CREATE TABLE shelf_%d ();", v)
		if slices.Contains(broken, v) {
			up += " SELECT 1 / 0;"
		}
		fsys[fmt.Sprintf("%06d_shelf.up.sql", v)] = &fstest.MapFile{Data: []byte(up)}
		fsys[fmt.Sprintf("%06d_shelf.down.sql", v)] = &fstest.MapFile{Data: fmt.Appendf(nil, "DROP TABLE shelf_%d;", v)}
	}
	m, err := migrate.New(t.Context(), pool, fsys)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	return m
}

func up(t *testing.T, m *migrate.Migrator) {
	t.Helper()
	if err := m.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s := status(t, m); !s.Current() {
		t.Fatalf("after Up: %+v", s)
	}
}

// refused holds m to refusing its database, which lacks the files of never.
func refused(t *testing.T, m *migrate.Migrator, at uint, never ...int) {
	t.Helper()
	if s := status(t, m); s.Skipped != len(never) || s.Version != at || s.Current() {
		t.Errorf("a database without %v: %+v", never, s)
	}
	ctx := t.Context()
	for name, call := range map[string]func() error{
		"Up":    func() error { return m.Up(ctx) },
		"To(1)": func() error { return m.To(ctx, 1) },
		"To(0)": func() error { return m.To(ctx, 0) },
	} {
		err := call()
		if !errors.Is(err, migrate.ErrSkipped) {
			t.Errorf("%s on a database without %v: %v", name, never, err)
			continue
		}
		for _, v := range never {
			if !strings.Contains(err.Error(), fmt.Sprintf("%d_shelf", v)) {
				t.Errorf("%s doesn't name %d: %v", name, v, err)
			}
		}
	}
	if err := m.Seed(ctx, migrate.Seed{Name: "x", Run: func(context.Context, pgx.Tx) error { return nil }}); !errors.Is(err, migrate.ErrNotCurrent) {
		t.Errorf("Seed on a database without %v: %v", never, err)
	}
	if s := status(t, m); s.Version != at {
		t.Errorf("a refused call moved the database: %+v", s)
	}
}

// A file that comes with a number below the database's was never run, and
// nothing said so: Up returned no error, and the database counted as current.
func TestASkippedMigrationIsRefused(t *testing.T) {
	pool := empty(t)
	up(t, numbered(t, pool, []int{1, 3}))
	up(t, numbered(t, pool, []int{1, 3}))
	refused(t, numbered(t, pool, []int{1, 2, 3}), 3, 2)
	refused(t, numbered(t, pool, []int{1, 2, 3, 4}), 3, 2) // 4 waits, and doesn't run
	if exists(t, pool, "shelf_4") {
		t.Error("a file above the one that was skipped ran")
	}
	m := numbered(t, pool, []int{1, 2, 3, 4})

	// The way out: what it does, by hand, and then Force.
	if _, err := pool.Exec(t.Context(), "CREATE TABLE shelf_2 ()"); err != nil {
		t.Fatal(err)
	}
	if err := m.Force(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	up(t, m)
	if err := m.To(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	up(t, m)
}

// A database from before the record has its number alone, and every file up to
// it is taken as run, once.
func TestADatabaseFromBeforeTheRecord(t *testing.T) {
	for name, tc := range map[string]struct {
		ran    []int
		first  []int // the files of the program that meets it first
		refuse bool  // that program
		later  []int
		never  []int
	}{
		"its own files":              {ran: []int{1, 2, 3}, first: []int{1, 2, 3}, later: []int{1, 2, 3, 4}},
		"a file that came later":     {ran: []int{1, 2, 3}, first: []int{1, 3}, later: []int{1, 2, 3}, never: []int{2}},
		"one that lacks its newest":  {ran: []int{1, 2, 3}, first: []int{1, 2, 4}, refuse: true, later: []int{1, 2, 3, 4}},
		"a program older than it is": {ran: []int{1, 2, 3, 4}, first: []int{1, 2}, refuse: true, later: []int{1, 2, 3, 4, 5}},
	} {
		t.Run(name, func(t *testing.T) {
			pool := empty(t)
			up(t, numbered(t, pool, tc.ran))
			if _, err := pool.Exec(t.Context(), "DROP TABLE schema_migrations_run"); err != nil {
				t.Fatal(err)
			}
			first := numbered(t, pool, tc.first)
			if s := status(t, first); s.Skipped != 0 {
				t.Errorf("before there is a record: %+v", s)
			}
			if err := first.Up(t.Context()); (err != nil) != tc.refuse || errors.Is(err, migrate.ErrSkipped) {
				t.Errorf("the first program: %v", err)
			}
			later := numbered(t, pool, tc.later)
			if len(tc.never) > 0 {
				refused(t, later, 3, tc.never...)
				return
			}
			up(t, later)
		})
	}
}

// What is recorded above the database's version says nothing: a file that
// failed there, or was undone, is no file that ran.
func TestAFileThatFailedOrWasUndoneDidNotRun(t *testing.T) {
	for name, leave := range map[string]func(t *testing.T, pool *pgxpool.Pool){
		"failed": func(t *testing.T, pool *pgxpool.Pool) {
			m := numbered(t, pool, []int{1, 2}, 2)
			if err := m.Up(t.Context()); err == nil {
				t.Fatal("a failing file: no error")
			}
			if err := m.Force(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
		},
		"undone": func(t *testing.T, pool *pgxpool.Pool) {
			m := numbered(t, pool, []int{1, 2})
			up(t, m)
			if err := m.To(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
		},
		"never got to": func(t *testing.T, pool *pgxpool.Pool) {
			up(t, numbered(t, pool, []int{1}))
			if _, err := pool.Exec(t.Context(), "INSERT INTO schema_migrations_run (version) VALUES (2)"); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			pool := empty(t)
			leave(t, pool)
			if s := status(t, numbered(t, pool, []int{1, 2})); s != (migrate.Status{Version: 1, Latest: 2}) {
				t.Errorf("%s: %+v", name, s)
			}
			up(t, numbered(t, pool, []int{1, 3}))
			refused(t, numbered(t, pool, []int{1, 2, 3}), 3, 2)
		})
		t.Run(name+", and again", func(t *testing.T) {
			pool := empty(t)
			leave(t, pool)
			up(t, numbered(t, pool, []int{1, 2, 3}))
		})
	}
}

// Force on a database that skipped nothing leaves nothing that reads as skipped.
func TestForceRecordsEveryFileUpToIt(t *testing.T) {
	pool := empty(t)
	m := numbered(t, pool, []int{1, 2, 3})
	ctx := t.Context()
	for _, v := range []uint{2, 3, 1, 0, 3} {
		if err := m.Force(ctx, v); err != nil {
			t.Fatal(err)
		}
		if s := status(t, m); s != (migrate.Status{Version: v, Latest: 3}) {
			t.Errorf("Force(%d): %+v", v, s)
		}
	}
}
