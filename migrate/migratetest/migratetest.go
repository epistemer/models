// Package migratetest gives an app's tests a PostgreSQL database of their
// own, with every migration applied, and checks that the migrations undo
// cleanly. The contract is models' interface §4.9 (A7).
package migratetest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/migrate"
)

// Pool creates a database for the test on the server of url, applies
// every migration, and returns a pool on it. The database is dropped at
// cleanup. url names a database the role can connect to, and the role
// needs CREATEDB. The test is skipped when url is "".
func Pool(t testing.TB, url string, migrations fs.FS) *pgxpool.Pool {
	t.Helper()
	pool := database(t, url)
	m, err := migrate.New(t.Context(), pool, migrations)
	if err != nil {
		t.Fatalf("migratetest: %v", err)
	}
	defer m.Close()
	if err := m.Up(t.Context()); err != nil {
		t.Fatalf("migratetest: up: %v", err)
	}
	return pool
}

// RoundTrip applies every migration, undoes them all, and applies them
// again, in a database of its own. It fails the test when a step fails, or
// when undoing them all leaves a table, view, type, sequence, function or
// extension behind. It is skipped when url is "".
func RoundTrip(t testing.TB, url string, migrations fs.FS) {
	t.Helper()
	pool := database(t, url)
	ctx := t.Context()
	m, err := migrate.New(ctx, pool, migrations)
	if err != nil {
		t.Fatalf("migratetest: %v", err)
	}
	defer m.Close()
	if err := m.Up(ctx); err != nil {
		t.Fatalf("migratetest: up: %v", err)
	}
	if err := m.To(ctx, 0); err != nil {
		t.Fatalf("migratetest: down: %v", err)
	}
	left, err := leftovers(ctx, pool)
	if err != nil {
		t.Fatalf("migratetest: %v", err)
	}
	if len(left) > 0 {
		t.Fatalf("migratetest: undoing every migration left %s", strings.Join(left, ", "))
	}
	if err := m.Up(ctx); err != nil {
		t.Fatalf("migratetest: up again: %v", err)
	}
}

// Fixtures runs each file of fixtures that matches pattern (fs.Glob), in
// name order, in one transaction on pool.
func Fixtures(t testing.TB, pool *pgxpool.Pool, fixtures fs.FS, pattern string) {
	t.Helper()
	names, err := fs.Glob(fixtures, pattern)
	if err != nil {
		t.Fatalf("migratetest: fixtures %q: %v", pattern, err)
	}
	if len(names) == 0 {
		t.Fatalf("migratetest: no fixture matches %q", pattern)
	}
	slices.Sort(names)
	ctx := t.Context()
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, n := range names {
			b, err := fs.ReadFile(fixtures, n)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(b)); err != nil {
				return fmt.Errorf("%s: %w", n, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("migratetest: fixtures: %v", err)
	}
}

// database creates a database for t and returns a pool on it; both go at
// cleanup.
func database(t testing.TB, url string) *pgxpool.Pool {
	t.Helper()
	if url == "" {
		t.Skip("migratetest: no database url")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("migratetest: connecting: %v", err)
	}
	defer admin.Close(context.WithoutCancel(ctx))
	b := make([]byte, 8)
	rand.Read(b)
	name := "migratetest_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("migratetest: creating a database (the role needs CREATEDB): %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		c, err := pgx.Connect(ctx, url)
		if err != nil {
			t.Errorf("migratetest: dropping %s: %v", name, err)
			return
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("migratetest: dropping %s: %v", name, err)
		}
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("migratetest: %v", err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("migratetest: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// leftovers lists what remains in the database's own schemas besides
// golang-migrate's and the seeds' tables.
func leftovers(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	const q = `
SELECT 'table ' || c.oid::regclass::text FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg_toast%'
    AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')
    AND c.relname NOT IN ('schema_migrations', 'schema_migrations_run', 'schema_migrations_run_id_seq', 'schema_seeds')
    AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = c.oid AND d.deptype = 'e')
UNION ALL
SELECT 'type ' || t.oid::regtype::text FROM pg_type t
  JOIN pg_namespace n ON n.oid = t.typnamespace
  WHERE n.nspname NOT IN ('pg_catalog', 'information_schema') AND n.nspname NOT LIKE 'pg_toast%'
    AND t.typtype IN ('e', 'd', 'c', 'r') AND (t.typrelid = 0 OR t.typtype = 'c' AND
      (SELECT relkind FROM pg_class WHERE oid = t.typrelid) = 'c')
    AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = t.oid AND d.deptype = 'e')
UNION ALL
SELECT 'function ' || p.oid::regprocedure::text FROM pg_proc p
  JOIN pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname NOT IN ('pg_catalog', 'information_schema')
    AND NOT EXISTS (SELECT 1 FROM pg_depend d WHERE d.objid = p.oid AND d.deptype = 'e')
UNION ALL
SELECT 'extension ' || extname FROM pg_extension WHERE extname <> 'plpgsql'
ORDER BY 1`
	rows, err := pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
