package migrate

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	gm "github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// golang-migrate keeps one number for a database: the newest version that it
// ran. A file that comes later with a smaller number is never run, and nothing
// says so. So every run is kept too, in schema_migrations_run (A13), and
// whatRan reads from it which versions the database has.
//
// A row is written before its file runs and finished after it, and is never
// deleted. A runner that dies in between leaves one that never finished, and
// whether its file ran is told by golang-migrate's number (record.open).

// Direction is what a Run did.
type Direction string

const (
	// Up ran a version's up file.
	Up Direction = "up"
	// Late ran a version's up file on a database that was past it already, as
	// AskSkipped and RunSkipped have Up do.
	Late Direction = "late"
	// Down ran a version's down file.
	Down Direction = "down"
	// Forced is a call of Force: nothing ran, and the database was said to be
	// at this version. 0 is a database with no migration applied.
	Forced Direction = "forced"
	// Assumed is a version that was taken as run, without a run on record:
	// one from before the record was kept, one below a version that was
	// forced, or one whose runner died before it could say how it ended.
	Assumed Direction = "assumed"
)

// Run is one run of a migration on a database, as Runs lists them.
type Run struct {
	Version   uint
	Name      string // add_loans in 2_add_loans.up.sql; empty when no file has the version
	Direction Direction
	StartedAt time.Time // of one that is Assumed, when that was recorded
	// FinishedAt is zero while the file runs, and stays so when its runner
	// died before it could say how it ended.
	FinishedAt time.Time
	Error      string // why it failed, without the file's text; empty when it didn't
}

// Runs lists every migration that ran on the database, the newest first:
// those that failed, those that were undone and calls of Force too. A run is
// never deleted. There are none before the first Up, To or Force.
func (m *Migrator) Runs(ctx context.Context) ([]Run, error) {
	runs, _, err := readRuns(ctx, m.pool)
	slices.Reverse(runs)
	return runs, err
}

// querier is what a connection, a transaction and a pool have in common.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// readRuns reads every run, the oldest first, and whether there is a record.
func readRuns(ctx context.Context, db querier) (runs []Run, kept bool, err error) {
	if err := db.QueryRow(ctx, "SELECT to_regclass('schema_migrations_run') IS NOT NULL").Scan(&kept); err != nil || !kept {
		return nil, false, err
	}
	rows, err := db.Query(ctx, "SELECT version, name, direction, started_at, finished_at, coalesce(error, '') FROM schema_migrations_run ORDER BY id")
	if err != nil {
		return nil, false, err
	}
	runs, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Run, error) {
		var r Run
		var version int64
		var finished *time.Time
		err := row.Scan(&version, &r.Name, &r.Direction, &r.StartedAt, &finished, &r.Error)
		r.Version = uint(version)
		if finished != nil {
			r.FinishedAt = *finished
		}
		return r, err
	})
	return runs, err == nil, err
}

// record is what the runs say of each version.
type record struct {
	ran map[uint]bool
	// open are the versions whose newest run failed or never finished, which
	// doesn't say whether it did its work: the connection may have gone just
	// after it. Only golang-migrate's number tells. A clean database at such a
	// version has it, and one below it hasn't. A dirty one is for Force to
	// settle.
	open map[uint]bool
	// tried are the versions that ran late to no end, with why.
	tried map[uint]string
}

// whatRan reads from the runs, the oldest first, which versions a database
// has: each version's newest run says so, and a Force that nothing above it
// is there.
func whatRan(runs []Run) record {
	rec := record{ran: map[uint]bool{}, open: map[uint]bool{}, tried: map[uint]string{}}
	for _, r := range runs {
		if r.Direction == Forced {
			for v := range rec.ran {
				if v > r.Version {
					delete(rec.ran, v)
					delete(rec.open, v)
				}
			}
		}
		ended := !r.FinishedAt.IsZero() && r.Error == ""
		delete(rec.tried, r.Version)
		switch r.Direction {
		case Up:
			rec.ran[r.Version], rec.open[r.Version] = ended, !ended
		case Late: // the database's number is above it, and says nothing of it
			rec.ran[r.Version], rec.open[r.Version] = ended, false
			if !ended {
				rec.tried[r.Version] = cmp.Or(r.Error, "its runner stopped before it could say how it ended")
			}
		case Down:
			rec.ran[r.Version], rec.open[r.Version] = false, !ended
		case Forced, Assumed: // a Force that failed is called again
			rec.ran[r.Version], rec.open[r.Version] = true, false
		}
	}
	return rec
}

// skipped are the files up to version, where the database is, that never ran
// on it, in order. A file 0 is never one: version is 0 too when none is applied.
func (m *Migrator) skipped(rec record, version uint) []uint {
	var never []uint
	for v := range m.versions {
		if v > 0 && v <= version && !rec.ran[v] && (v != version || !rec.open[v]) {
			never = append(never, v)
		}
	}
	slices.Sort(never)
	return never
}

// settleSkipped sees to it that a clean database at version ran every file up
// to it: it runs those that never did when o has it so, and refuses the
// database otherwise.
func (m *Migrator) settleSkipped(ctx context.Context, conn *pgxpool.Conn, version uint, o upOptions) error {
	runs, _, err := readRuns(ctx, conn)
	if err != nil {
		return err
	}
	rec := whatRan(runs)
	if rec.open[version] { // from here on the number says nothing of it
		if err := m.assume(ctx, conn, version); err != nil {
			return err
		}
	}
	never := m.skipped(rec, version)
	if len(never) == 0 {
		return nil
	}
	names := make([]string, len(never))
	for i, v := range never {
		names[i] = m.versions[v].base
		if why, ok := rec.tried[v]; ok {
			names[i] += " (it failed when it was run late: " + why + ")"
		}
	}
	at := strconv.FormatUint(uint64(version), 10)
	if f, ok := m.versions[version]; ok {
		at = f.number()
	}
	why := ""
	if o.late != nil {
		var yes bool
		if yes, why, err = o.late(ctx, names, at); err != nil {
			return err
		}
		if yes {
			for _, v := range never {
				if err := m.runLate(ctx, conn, v, version); err != nil {
					return err
				}
			}
			return nil
		}
	}
	return fmt.Errorf("%w: it is at version %s without %s%s; start from a database that ran them in order, or make their changes by hand and then Force(%d)",
		ErrSkipped, at, strings.Join(names, ", "), why, version)
}

// keepNumber is golang-migrate's driver for a file that runs late: the
// database stays at its version, and clean.
type keepNumber struct{ database.Driver }

func (keepNumber) SetVersion(int, bool) error { return nil }

// runLate runs v's up file on a clean database that is at version, past v. One
// that fails leaves the database where it was, still without v, and so refused
// the next time too.
func (m *Migrator) runLate(ctx context.Context, conn *pgxpool.Conn, v, version uint) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f := m.versions[v]
	fail := func(err error) error {
		return fmt.Errorf("migrate: running %s late, on a database at %d: %w", f.base, version, err)
	}
	body, _, err := m.src.ReadUp(v)
	if errors.Is(err, fs.ErrNotExist) {
		body = nil // a version with a down file alone does nothing
	} else if err != nil {
		return fail(err)
	}
	file, err := gm.NewMigration(body, f.name, v, int(version))
	if err != nil {
		return fail(err)
	}
	late, err := gm.NewWithInstance("iofs", m.src, "pgx5", keepNumber{m.drv})
	if err != nil {
		return fail(err)
	}
	late.LockTimeout = lockTimeout(ctx)
	id, err := begin(ctx, conn, v, f.name, Late)
	if err != nil {
		return err
	}
	if err := finishRun(ctx, conn, id, late.Run(file)); err != nil {
		return fail(err)
	}
	return nil
}

// beginStep records the run of the file that golang-migrate runs next on its
// way from version to target, and tells which way that is. applied is false when no
// version is yet.
func (m *Migrator) beginStep(ctx context.Context, conn *pgxpool.Conn, version uint, applied bool, target uint) (step int, id int64, err error) {
	if target < version {
		id, err = begin(ctx, conn, version, m.versions[version].name, Down)
		return -1, id, err
	}
	next := target
	for v := range m.versions {
		if v > version || !applied {
			next = min(next, v)
		}
	}
	id, err = begin(ctx, conn, next, m.versions[next].name, Up)
	return 1, id, err
}

// beginForce records a call of Force, and as assumed every file below version
// that never ran: what Force says is that the database has them.
func (m *Migrator) beginForce(ctx context.Context, conn *pgxpool.Conn, version uint) (id int64, err error) {
	err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		runs, kept, err := readRuns(ctx, tx)
		if err != nil {
			return err
		}
		if !kept {
			if _, err := tx.Exec(ctx, createRuns); err != nil {
				return err
			}
		}
		for _, v := range m.skipped(whatRan(runs), version) {
			if v == version {
				continue
			}
			if err := m.assume(ctx, tx, v); err != nil {
				return err
			}
		}
		id, err = begin(ctx, tx, version, m.versions[version].name, Forced)
		return err
	})
	return id, err
}

const createRuns = `CREATE TABLE schema_migrations_run (
	id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	version bigint NOT NULL,
	name text NOT NULL,
	direction text NOT NULL,
	started_at timestamptz NOT NULL DEFAULT clock_timestamp(),
	finished_at timestamptz,
	error text
)`

// keepRecord makes the record of a database that has none. golang-migrate's
// number is all there is to tell what ran before: every file up to it is
// assumed, once. A database that is newer than the files is left to the
// program whose files it ran.
func (m *Migrator) keepRecord(ctx context.Context, conn *pgxpool.Conn) error {
	_, kept, err := readRuns(ctx, conn)
	if err != nil || kept {
		return err
	}
	st, _, err := m.number(ctx)
	if err != nil || st.Version > st.Latest {
		return err
	}
	return pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, createRuns); err != nil {
			return err
		}
		before := m.skipped(whatRan(nil), st.Version)
		if _, ok := m.versions[st.Version]; !ok && st.Version > 0 {
			before = append(before, st.Version) // a file that this program lacks
		}
		for _, v := range before {
			if err := m.assume(ctx, tx, v); err != nil {
				return err
			}
		}
		return nil
	})
}

// assume records that the database has version, though nothing told of a run.
func (m *Migrator) assume(ctx context.Context, db querier, version uint) error {
	id, err := begin(ctx, db, version, m.versions[version].name, Assumed)
	if err != nil {
		return err
	}
	return finishRun(ctx, db, id, nil)
}

// begin records a run that is about to start.
func begin(ctx context.Context, db querier, version uint, name string, d Direction) (id int64, err error) {
	err = db.QueryRow(ctx, "INSERT INTO schema_migrations_run (version, name, direction) VALUES ($1, $2, $3) RETURNING id", int64(version), name, string(d)).Scan(&id)
	return id, err
}

// finishRun records how the run ended, ran being its error, and returns ran.
// A cancelled ctx doesn't stop it: the file has run.
func finishRun(ctx context.Context, db querier, id int64, ran error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	err := db.QueryRow(ctx, "UPDATE schema_migrations_run SET finished_at = clock_timestamp(), error = nullif($2, '') WHERE id = $1 RETURNING id", id, reason(ran)).Scan(&id)
	if err != nil {
		return errors.Join(ran, fmt.Errorf("migrate: recording how a migration ended: %w", err))
	}
	return ran
}

// reason is why a run failed, without the text of its file, which
// golang-migrate's error has whole, and without a row's values, which
// PostgreSQL's detail may have: the record is never deleted.
func reason(err error) string {
	if err == nil {
		return ""
	}
	var file database.Error
	if !errors.As(err, &file) {
		return err.Error()
	}
	var pg *pgconn.PgError
	switch {
	case !errors.As(file.OrigErr, &pg):
		return fmt.Sprintf("%s: %v", file.Err, file.OrigErr)
	case pg.Position > 0 && file.Line > 0:
		return fmt.Sprintf("line %d: %s (SQLSTATE %s)", file.Line, pg.Message, pg.Code)
	}
	return fmt.Sprintf("%s (SQLSTATE %s)", pg.Message, pg.Code)
}
