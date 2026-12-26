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
		"undone by hand": func(t *testing.T, pool *pgxpool.Pool) {
			m := numbered(t, pool, []int{1, 2})
			up(t, m)
			if _, err := pool.Exec(t.Context(), "DROP TABLE shelf_2"); err != nil {
				t.Fatal(err)
			}
			if err := m.Force(t.Context(), 1); err != nil {
				t.Fatal(err)
			}
		},
		"never got to": func(t *testing.T, pool *pgxpool.Pool) {
			up(t, numbered(t, pool, []int{1}))
			if _, err := pool.Exec(t.Context(), "INSERT INTO schema_migrations_run (version, name, direction) VALUES (2, 'shelf', 'up')"); err != nil {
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

// history is every run of m's database, the oldest first, as "2 shelf up"; one
// that failed ends in "failed", and one without a finish in "unfinished".
func history(t *testing.T, m *migrate.Migrator) []string {
	t.Helper()
	runs, err := m.Runs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var h []string
	for i, r := range slices.Backward(runs) {
		line := strings.TrimSpace(fmt.Sprintf("%d %s %s", r.Version, r.Name, r.Direction))
		if r.Error != "" {
			line += " failed"
		}
		if r.FinishedAt.IsZero() {
			line += " unfinished"
		} else if r.FinishedAt.Before(r.StartedAt) {
			t.Errorf("run %d finished before it started: %+v", i, r)
		}
		if i > 0 && r.StartedAt.After(runs[i-1].StartedAt) {
			t.Errorf("run %d isn't older than the one before it: %+v", i, runs)
		}
		h = append(h, line)
	}
	return h
}

func wantHistory(t *testing.T, m *migrate.Migrator, want ...string) {
	t.Helper()
	if got := history(t, m); !slices.Equal(got, want) {
		t.Errorf("the runs:\n got %q\nwant %q", got, want)
	}
}

// Every run is kept, whatever comes after it.
func TestRuns(t *testing.T) {
	pool := empty(t)
	ctx := t.Context()
	m := numbered(t, pool, []int{1, 2})
	wantHistory(t, m) // before there is a record
	up(t, m)
	up(t, m) // nothing to do is no run
	if err := m.To(ctx, 1); err != nil {
		t.Fatal(err)
	}
	up(t, m)
	broken := numbered(t, pool, []int{1, 2, 3}, 3)
	if err := broken.Up(ctx); err == nil {
		t.Fatal("a failing file: no error")
	}
	if err := broken.Force(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if err := broken.To(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := broken.Force(ctx, 0); err != nil {
		t.Fatal(err)
	}
	wantHistory(t, m, "1 shelf up", "2 shelf up", "2 shelf down", "2 shelf up", "3 shelf up failed",
		"2 shelf forced", "2 shelf down", "1 shelf down", "0  forced")

	runs, err := m.Runs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := runs[4].Error, "division by zero (SQLSTATE 22012)"; got != want {
		t.Errorf("why 3 failed: %q, want %q", got, want)
	}
}

// The record is never deleted, so why a file failed has neither the file's text
// nor a row's values.
func TestWhyARunFailed(t *testing.T) {
	for name, tc := range map[string]struct{ file, want string }{
		"a line":        {"CREATE TABLE a ();\n-- hush\n\nSELECT nowhere;", `line 4: column "nowhere" does not exist (SQLSTATE 42703)`},
		"no line":       {"CREATE TABLE a ();\n-- hush\nCREATE TABLE a ();", `relation "a" already exists (SQLSTATE 42P07)`},
		"a row's value": {"CREATE TABLE a (b text UNIQUE); INSERT INTO a VALUES ('hush'), ('hush');", `duplicate key value violates unique constraint "a_b_key" (SQLSTATE 23505)`},
	} {
		t.Run(name, func(t *testing.T) {
			m, err := migrate.New(t.Context(), empty(t), fstest.MapFS{"1_a.up.sql": {Data: []byte(tc.file)}})
			if err != nil {
				t.Fatal(err)
			}
			defer m.Close()
			if err := m.Up(t.Context()); err == nil {
				t.Fatal("no error")
			}
			runs, err := m.Runs(t.Context())
			if err != nil || len(runs) != 1 || runs[0].Error != tc.want {
				t.Errorf("%+v, %v, want %q", runs, err, tc.want)
			}
		})
	}
}

// A runner that dies leaves a run without a finish. Whether its file ran is
// told by the database's number, so that neither a whole database is refused
// nor a missing file passed over.
func TestARunnerThatDied(t *testing.T) {
	for name, tc := range map[string]struct {
		to        uint // where the database is
		version   int
		direction string
		ran       bool
	}{
		"after an up file ran":        {to: 2, version: 2, direction: "up", ran: true},
		"before an up file ran":       {to: 1, version: 2, direction: "up"},
		"after a down file ran":       {to: 1, version: 2, direction: "down"},
		"before a down file ran":      {to: 2, version: 2, direction: "down", ran: true},
		"before the oldest file ran":  {to: 0, version: 1, direction: "up"},
		"after the oldest was undone": {to: 0, version: 1, direction: "down"},
	} {
		for _, failed := range []bool{false, true} { // or could say no more than that its connection had gone
			t.Run(fmt.Sprintf("%s, failed %v", name, failed), func(t *testing.T) {
				pool := empty(t)
				ctx := t.Context()
				m := numbered(t, pool, []int{1, 2})
				if err := m.To(ctx, tc.to); err != nil {
					t.Fatal(err)
				}
				if tc.to == 0 {
					if err := m.Force(ctx, 0); err != nil { // makes the record
						t.Fatal(err)
					}
				}
				if _, err := pool.Exec(ctx, `INSERT INTO schema_migrations_run (version, name, direction, finished_at, error)
					VALUES ($1, 'shelf', $2, CASE WHEN $3 THEN now() END, CASE WHEN $3 THEN 'gone' END)`, tc.version, tc.direction, failed); err != nil {
					t.Fatal(err)
				}
				if s := status(t, m); s != (migrate.Status{Version: tc.to, Latest: 2}) {
					t.Errorf("%+v", s)
				}
				if tc.ran {
					up(t, m)
					up(t, numbered(t, pool, []int{1, 2, 3}))
					up(t, numbered(t, pool, []int{1, 2, 3}))
				} else {
					// A program without the file goes past it, and one that has it is told.
					var files []int
					for v := 1; v < tc.version; v++ {
						files = append(files, v)
					}
					up(t, numbered(t, pool, append(files, 3)))
					later := numbered(t, pool, append(files, tc.version, 3))
					refused(t, later, 3, tc.version)
				}
			})
		}
	}
}

func TestADatabaseFromBeforeTheRecordIsAssumed(t *testing.T) {
	pool := empty(t)
	m := numbered(t, pool, []int{1, 2, 3})
	if err := m.To(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "DROP TABLE schema_migrations_run"); err != nil {
		t.Fatal(err)
	}
	up(t, m)
	wantHistory(t, m, "1 shelf assumed", "2 shelf assumed", "3 shelf up")
}

// Force says that the database has every file up to its version.
func TestForceAssumesWhatIsBelowIt(t *testing.T) {
	pool := empty(t)
	up(t, numbered(t, pool, []int{1, 3}))
	m := numbered(t, pool, []int{1, 2, 3})
	if err := m.Force(t.Context(), 3); err != nil {
		t.Fatal(err)
	}
	wantHistory(t, m, "1 shelf up", "3 shelf up", "2 shelf assumed", "3 shelf forced")
	if s := status(t, m); !s.Current() {
		t.Errorf("%+v", s)
	}
}

func TestAFileNumberedZero(t *testing.T) {
	pool := empty(t)
	m := numbered(t, pool, []int{0, 1})
	up(t, m)
	wantHistory(t, m, "0 shelf up", "1 shelf up")
}
