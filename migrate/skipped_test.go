package migrate_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/iotest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/migrate"
)

// behind is a database that has run 1, 4 and 5, and a program with files 2 and
// 3 too, and 6, which is new. Those of broken fail.
func behind(t *testing.T, broken ...int) (*pgxpool.Pool, *migrate.Migrator) {
	t.Helper()
	pool := empty(t)
	up(t, numbered(t, pool, []int{1, 4, 5}))
	return pool, numbered(t, pool, []int{1, 2, 3, 4, 5, 6}, broken...)
}

var (
	before = []string{"1 shelf up", "4 shelf up", "5 shelf up"}
	late   = append(slices.Clone(before), "2 shelf late", "3 shelf late", "6 shelf up")
)

const (
	question = `2 migrations never ran on this database, which is already at 000005:
  000002_shelf
  000003_shelf
`
	prompt = "Run them now, the oldest first? [Y/n] "
)

func TestRunSkipped(t *testing.T) {
	_, m := behind(t)
	if err := m.Up(t.Context(), migrate.RunSkipped()); err != nil {
		t.Fatal(err)
	}
	wantHistory(t, m, late...)
	if s := status(t, m); s != (migrate.Status{Version: 6, Latest: 6}) {
		t.Errorf("%+v", s)
	}
	// They are files like any other from here on.
	up(t, m)
	if err := m.To(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	if err := m.Up(t.Context(), migrate.RunSkipped()); err != nil {
		t.Fatal(err)
	}
}

func TestAskSkipped(t *testing.T) {
	for name, tc := range map[string]struct {
		in   string
		asks int
		yes  bool
	}{
		"yes":                       {in: "y\n", asks: 1, yes: true},
		"yes, in a word":            {in: " Yes \r\n", asks: 1, yes: true},
		"yes, and the end":          {in: "y", asks: 1, yes: true},
		"an empty line":             {in: "\n", asks: 1, yes: true},
		"an empty line, on Windows": {in: "\r\n", asks: 1, yes: true},
		"no":                        {in: "n\n", asks: 1},
		"no, in a word":             {in: "NO\n", asks: 1},
		"the end":                   {in: "", asks: 1},
		"the end after spaces":      {in: "  ", asks: 1},
		"another word, then yes":    {in: "what?\ny\n", asks: 2, yes: true},
		"another word, and the end": {in: "what?", asks: 1},
		"other words":               {in: "a\nb\nc\ny\n", asks: 3},
	} {
		t.Run(name, func(t *testing.T) {
			_, m := behind(t)
			var out bytes.Buffer
			err := m.Up(t.Context(), migrate.AskSkipped(strings.NewReader(tc.in), &out))
			if want := question + strings.Repeat(prompt, tc.asks); out.String() != want {
				t.Errorf("asked:\n%s\nwant:\n%s", &out, want)
			}
			if tc.yes {
				if err != nil {
					t.Fatal(err)
				}
				wantHistory(t, m, late...)
				return
			}
			refusal(t, err)
			wantHistory(t, m, before...)
			refused(t, m, 5, 2, 3)
		})
	}
}

func refusal(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, migrate.ErrSkipped) || !strings.Contains(err.Error(), "at version 000005 without 000002_shelf, 000003_shelf") {
		t.Errorf("%v, want ErrSkipped that names 2 and 3", err)
	}
}

func TestAskSkippedAboutOne(t *testing.T) {
	pool := empty(t)
	up(t, numbered(t, pool, []int{1, 3}))
	var out bytes.Buffer
	if err := numbered(t, pool, []int{1, 2, 3}).Up(t.Context(), migrate.AskSkipped(strings.NewReader("\n"), &out)); err != nil {
		t.Fatal(err)
	}
	if want := "Migration 000002_shelf never ran on this database, which is already at 000003.\nRun it now? [Y/n] "; out.String() != want {
		t.Errorf("asked %q, want %q", &out, want)
	}
}

// A database that has every file is asked nothing.
func TestAskSkippedAboutNone(t *testing.T) {
	pool := empty(t)
	never := iotest.ErrReader(errors.New("read"))
	var out bytes.Buffer
	for range 2 {
		if err := numbered(t, pool, []int{1, 2, 3}).Up(t.Context(), migrate.AskSkipped(never, &out)); err != nil {
			t.Fatal(err)
		}
	}
	if out.Len() > 0 {
		t.Errorf("asked %q", &out)
	}
}

// Nobody is at a server's input: an empty line there would be a yes.
func TestAskSkippedWithoutATerminal(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteString("\n\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	pipe, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	defer w.Close()
	if _, err := w.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	closed, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	for name, in := range map[string]io.Reader{"a file": file, "a pipe": pipe, "no input": null, "a closed one": closed, "no file": (*os.File)(nil), "nil": nil} {
		t.Run(name, func(t *testing.T) {
			_, m := behind(t)
			var out bytes.Buffer
			err := m.Up(t.Context(), migrate.AskSkipped(in, &out))
			refusal(t, err)
			wantHistory(t, m, before...)
			if name != "no input" && (out.Len() > 0 || !strings.Contains(err.Error(), "no terminal")) {
				t.Errorf("asked %q: %v", &out, err)
			}
		})
	}
}

func TestAskSkippedThatCannotAsk(t *testing.T) {
	gone := errors.New("gone")
	for name, opt := range map[string]migrate.UpOption{
		"in":  migrate.AskSkipped(iotest.ErrReader(gone), io.Discard),
		"out": migrate.AskSkipped(strings.NewReader("y\n"), broken{gone}),
	} {
		t.Run(name, func(t *testing.T) {
			_, m := behind(t)
			if err := m.Up(t.Context(), opt); !errors.Is(err, gone) {
				t.Errorf("%v, want %v", err, gone)
			}
			wantHistory(t, m, before...)
		})
	}
}

type broken struct{ err error }

func (b broken) Write([]byte) (int, error) { return 0, b.err }

// A question nobody answers ends with the context, and lets the others go on.
func TestAskSkippedEndsWithItsContext(t *testing.T) {
	_, m := behind(t)
	in, w := io.Pipe()
	defer w.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := m.Up(ctx, migrate.AskSkipped(in, io.Discard)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("%v, want the context's error", err)
	}
	wantHistory(t, m, before...)
	if err := m.Up(t.Context(), migrate.RunSkipped()); err != nil {
		t.Fatal(err)
	}
}

func TestTheLastOptionCounts(t *testing.T) {
	_, m := behind(t)
	refusal(t, m.Up(t.Context(), migrate.RunSkipped(), migrate.AskSkipped(strings.NewReader("n\n"), io.Discard)))
	if err := m.Up(t.Context(), migrate.AskSkipped(strings.NewReader("n\n"), io.Discard), migrate.RunSkipped()); err != nil {
		t.Fatal(err)
	}
}

// A late file that fails leaves the database where it was, with nothing after
// it run, and is met again by the next Up.
func TestALateFileThatFails(t *testing.T) {
	pool, m := behind(t, 3)
	err := m.Up(t.Context(), migrate.RunSkipped())
	if err == nil || errors.Is(err, migrate.ErrSkipped) || !strings.Contains(err.Error(), "000003_shelf late") || !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("%v", err)
	}
	failed := append(slices.Clone(before), "2 shelf late", "3 shelf late failed")
	wantHistory(t, m, failed...)
	if exists(t, pool, "shelf_3") || exists(t, pool, "shelf_6") {
		t.Error("a part of the file that failed stayed, or a newer one ran")
	}
	refused(t, m, 5, 3) // clean, at 5, and without 3 alone

	var out bytes.Buffer
	if err := m.Up(t.Context(), migrate.AskSkipped(strings.NewReader("n\n"), &out)); !errors.Is(err, migrate.ErrSkipped) {
		t.Errorf("%v", err)
	}
	if want := "000003_shelf (it failed when it was run late: division by zero (SQLSTATE 22012))"; !strings.Contains(out.String(), want) {
		t.Errorf("asked %q, without %q", &out, want)
	}

	// Once the file is mended it runs.
	mended := numbered(t, pool, []int{1, 2, 3, 4, 5, 6})
	if err := mended.Up(t.Context(), migrate.RunSkipped()); err != nil {
		t.Fatal(err)
	}
	wantHistory(t, m, append(failed, "3 shelf late", "6 shelf up")...)
}

// A runner that died in a late file leaves it as one that never ran.
func TestALateFileWhoseRunnerDied(t *testing.T) {
	pool, m := behind(t)
	if _, err := pool.Exec(t.Context(), "INSERT INTO schema_migrations_run (version, name, direction) VALUES (2, 'shelf', 'late')"); err != nil {
		t.Fatal(err)
	}
	refused(t, m, 5, 2, 3)
	if err := m.Up(t.Context(), migrate.RunSkipped()); err != nil {
		t.Fatal(err)
	}
}

// A context that ends while a file runs late stops Up after that file.
func TestCancelWhileAFileRunsLate(t *testing.T) {
	pool := empty(t)
	up(t, numbered(t, pool, []int{1, 3}))
	fsys := fstest.MapFS{
		"1_shelf.up.sql": {}, "2_slow.up.sql": {Data: []byte("SELECT pg_sleep(0.6)")},
		"3_shelf.up.sql": {}, "4_shelf.up.sql": {Data: []byte("CREATE TABLE shelf_4 ()")},
	}
	for name, last := range map[string]string{"with a new file": "", "with none": "4_shelf.up.sql"} {
		delete(fsys, last)
		m, err := migrate.New(t.Context(), pool, fsys)
		if err != nil {
			t.Fatal(err)
		}
		defer m.Close()
		if _, err := pool.Exec(t.Context(), "DELETE FROM schema_migrations_run WHERE version = 2"); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
		defer cancel()
		if err := m.Up(ctx, migrate.RunSkipped()); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s: %v, want the context's error", name, err)
		}
		wantHistory(t, m, "1 shelf up", "3 shelf up", "2 slow late")
	}
}

// Two servers that start at once run each file once.
func TestTwoRunnersOfASkippedFile(t *testing.T) {
	for name, opt := range map[string]func() migrate.UpOption{
		"RunSkipped": migrate.RunSkipped,
		"AskSkipped": func() migrate.UpOption { return migrate.AskSkipped(strings.NewReader("\n"), io.Discard) },
	} {
		t.Run(name, func(t *testing.T) {
			pool, m := behind(t)
			var wg sync.WaitGroup
			for _, r := range []*migrate.Migrator{m, numbered(t, pool, []int{1, 2, 3, 4, 5, 6})} {
				wg.Go(func() {
					if err := r.Up(t.Context(), opt()); err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			wantHistory(t, m, late...)
		})
	}
}
