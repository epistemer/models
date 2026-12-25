package migrate

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// golang-migrate keeps one number for a database: the newest version that it
// ran. A file that comes later with a smaller number is never run, and nothing
// says so. So the versions that ran are kept too, in schema_migrations_run
// (A13).
//
// A version is recorded before its file runs. A runner that dies in between
// leaves a record above the database's version, which says nothing: only those
// at or below it count, and the next step up drops the rest. The other way
// round, it would leave a version that ran and has no record, and a database
// that is whole would be refused.

// querier is what a connection and a pool have in common.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func hasRecord(ctx context.Context, db querier) (ok bool, err error) {
	err = db.QueryRow(ctx, "SELECT to_regclass('schema_migrations_run') IS NOT NULL").Scan(&ok)
	return ok, err
}

// keepRecord makes the record where there is none yet. A database from before
// it has only its number: every file up to that is taken as run, once. One
// that is newer than the files is left to the program whose files it ran.
func (m *Migrator) keepRecord(ctx context.Context, conn *pgxpool.Conn) error {
	kept, err := hasRecord(ctx, conn)
	if err != nil || kept {
		return err
	}
	st, err := m.status(ctx, conn)
	if err != nil || st.Version > st.Latest {
		return err
	}
	return m.recordAllTo(ctx, conn, st.Version)
}

// recordAllTo records every file up to version, and version itself, as run,
// and nothing above it.
func (m *Migrator) recordAllTo(ctx context.Context, conn *pgxpool.Conn, version uint) error {
	ran := []int64{}
	if version > 0 {
		ran = append(ran, int64(version))
	}
	for v := range m.versions {
		if v <= version {
			ran = append(ran, int64(v))
		}
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations_run (
			version bigint PRIMARY KEY,
			recorded_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
			return err
		}
		return record(ctx, tx, version, ran)
	})
}

// recordNext records the file after version, which is about to run.
func (m *Migrator) recordNext(ctx context.Context, conn *pgxpool.Conn, version uint) error {
	next := m.latest
	for v := range m.versions {
		if v > version && v < next {
			next = v
		}
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error { return record(ctx, tx, version, []int64{int64(next)}) })
}

// record drops what is above version and records ran.
func record(ctx context.Context, tx pgx.Tx, version uint, ran []int64) error {
	if _, err := tx.Exec(ctx, "DELETE FROM schema_migrations_run WHERE version > $1", int64(version)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO schema_migrations_run (version) SELECT unnest($1::bigint[]) ON CONFLICT DO NOTHING", ran)
	return err
}

// skipped are the files up to version that have no record, in order. Before
// there is a record there are none to tell.
func (m *Migrator) skipped(ctx context.Context, db querier, version uint) ([]uint, error) {
	kept, err := hasRecord(ctx, db)
	if err != nil || !kept {
		return nil, err
	}
	rows, err := db.Query(ctx, "SELECT version FROM schema_migrations_run")
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, err
	}
	var never []uint
	for v := range m.versions {
		if v <= version && !slices.Contains(all, int64(v)) {
			never = append(never, v)
		}
	}
	slices.Sort(never)
	return never, nil
}

// skippedErr names the files that never ran on a database at version.
func (m *Migrator) skippedErr(ctx context.Context, conn *pgxpool.Conn, version uint) error {
	never, err := m.skipped(ctx, conn, version)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(never))
	for _, v := range never {
		names = append(names, m.versions[v])
	}
	return fmt.Errorf("%w: it is at version %d without %s; start from a database that ran them in order, or make their changes by hand and then Force(%d)",
		ErrSkipped, version, strings.Join(names, ", "), version)
}
