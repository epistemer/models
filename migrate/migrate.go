// Package migrate applies an app's migrations and seeds to its PostgreSQL
// database. The migrations are golang-migrate's files, in the directory
// that is also sqlc's schema; seeds are SQL data an environment adds once,
// each recorded by name. The contract is models' interface §4.8 (A7).
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	gm "github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database"
	pgxm "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	"github.com/golang-migrate/migrate/v4/source"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
)

var (
	// ErrDirty is wrapped by every call on a database that a failed
	// migration left dirty, until Force.
	ErrDirty = errors.New("migrate: the database is dirty")
	// ErrAhead is wrapped by Up and To when the database's version is newer
	// than every file.
	ErrAhead = errors.New("migrate: the database is newer than the files")
	// ErrSkipped is wrapped by Up and To when a file at or below the
	// database's version never ran on it, until Force.
	ErrSkipped = errors.New("migrate: the database never ran a migration")
	// ErrNotCurrent is wrapped by Seed unless the database is clean and at
	// the newest version in the files.
	ErrNotCurrent = errors.New("migrate: migrations aren't current")
)

// defaultLockTimeout is golang-migrate's, used when the context has no
// deadline.
const defaultLockTimeout = 15 * time.Second

// Migrator applies one app's migrations and seeds to one database.
type Migrator struct {
	pool     *pgxpool.Pool
	src      source.Driver
	db       *sql.DB
	drv      database.Driver
	m        *gm.Migrate
	latest   uint
	versions map[uint]file
}

// Status is where a database stands against the files.
type Status struct {
	Version uint // 0: none applied
	Dirty   bool
	Latest  uint // the newest version in the files
	Skipped int  // how many files at or below Version never ran
}

// Current reports a clean database at Latest that skipped none of the files.
func (s Status) Current() bool { return !s.Dirty && s.Version == s.Latest && s.Skipped == 0 }

// New takes the app's pool and its migrations: the files at the root of
// migrations, named as golang-migrate names them. New creates
// schema_migrations when it is missing, and holds one of the pool's
// connections until Close.
func New(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) (*Migrator, error) {
	if pool == nil {
		return nil, errors.New("migrate: New needs a pool")
	}
	if migrations == nil {
		return nil, errors.New("migrate: New needs the migrations")
	}
	src, err := iofs.New(migrations, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: reading the migrations: %w", err)
	}
	versions, latest, err := allVersions(migrations)
	if err != nil {
		src.Close()
		return nil, err
	}
	db := stdlib.OpenDBFromPool(pool)
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		src.Close()
		return nil, err
	}
	drv, err := pgxm.WithInstance(db, &pgxm.Config{})
	if err != nil {
		db.Close()
		src.Close()
		return nil, err
	}
	mg := &Migrator{pool: pool, src: src, db: db, drv: drv, latest: latest, versions: versions}
	if mg.m, err = gm.NewWithInstance("iofs", src, "pgx5", drv); err != nil {
		drv.Close()
		src.Close()
		return nil, err
	}
	return mg, nil
}

// file is what a version's files are called.
type file struct {
	base string // 0002_add_loans, of 0002_add_loans.up.sql
	name string // add_loans
}

// number is the version as its file writes it, zeros in front included.
func (f file) number() string { return strings.TrimSuffix(f.base, "_"+f.name) }

// allVersions reads the files' names as golang-migrate does: every version,
// and the newest (0 when there are none).
func allVersions(migrations fs.FS) (map[uint]file, uint, error) {
	entries, err := fs.ReadDir(migrations, ".")
	if err != nil {
		return nil, 0, fmt.Errorf("migrate: reading the migrations: %w", err)
	}
	vs, latest := map[uint]file{}, uint(0)
	for _, e := range entries {
		f, err := source.DefaultParse(e.Name())
		if err != nil || e.IsDir() {
			continue
		}
		latest = max(latest, f.Version)
		if _, ok := vs[f.Version]; ok && f.Direction == source.Down {
			continue // the up file's name counts
		}
		number, _, _ := strings.Cut(e.Name(), "_")
		vs[f.Version] = file{base: number + "_" + f.Identifier, name: f.Identifier}
	}
	return vs, latest, nil
}

// Status reports the applied version, whether a failed migration left it
// dirty, the newest version in the files, and how many files up to the
// applied version never ran. It takes a second connection from the pool,
// besides the one New holds.
func (m *Migrator) Status(ctx context.Context) (Status, error) {
	return m.status(ctx, m.pool)
}

func (m *Migrator) status(ctx context.Context, db querier) (Status, error) {
	st, _, err := m.number(ctx)
	if err != nil {
		return Status{}, err
	}
	runs, kept, err := readRuns(ctx, db)
	if err != nil {
		return Status{}, err
	}
	if kept { // before there is a record there are no skipped files to tell
		st.Skipped = len(m.skipped(whatRan(runs), st.Version))
	}
	return st, nil
}

// number is the Status that golang-migrate's own table tells, without
// Skipped, and whether any version is applied: there may be a file 0.
func (m *Migrator) number(ctx context.Context) (st Status, applied bool, err error) {
	if err := ctx.Err(); err != nil {
		return Status{}, false, err
	}
	v, dirty, err := m.m.Version()
	if err != nil && !errors.Is(err, gm.ErrNilVersion) {
		return Status{}, false, err
	}
	return Status{Version: v, Dirty: dirty, Latest: m.latest}, err == nil, nil
}

// Up applies every migration not yet applied. Nothing to apply is no error.
//
// A file at or below the database's version that never ran there is refused
// with ErrSkipped, and nothing runs, unless an option says otherwise:
// AskSkipped asks whether to run it now, and RunSkipped runs it.
func (m *Migrator) Up(ctx context.Context, opts ...UpOption) error {
	var o upOptions
	for _, opt := range opts {
		opt(&o)
	}
	return m.locked(ctx, func(conn *pgxpool.Conn) error { return m.walk(ctx, conn, m.latest, o) })
}

// To migrates up or down to version; 0 undoes every migration and empties
// the seeds' record, since every seeded row went with the tables. A database
// that never ran one of the files up to its version is refused with
// ErrSkipped: Up settles it first.
func (m *Migrator) To(ctx context.Context, version uint) error {
	if _, ok := m.versions[version]; version != 0 && !ok {
		return fmt.Errorf("migrate: no migration %d in the files", version)
	}
	return m.locked(ctx, func(conn *pgxpool.Conn) error {
		if err := m.walk(ctx, conn, version, upOptions{}); err != nil {
			return err
		}
		if version == 0 {
			return m.forgetSeeds(ctx)
		}
		return nil
	})
}

// runnerLock is the advisory lock a Migrator holds for a whole Up, To or
// Seed, so a second runner (another replica starting) waits for the first
// and then finds its work done, instead of seeing a migration in progress
// as a dirty database. Its key is unique to the database and schema.
const runnerLock = `hashtextextended(current_database() || '.' || current_schema() || '.models.migrate', 0)`

// locked runs f while holding runnerLock on a connection from the pool,
// waiting for it as long as the context allows.
func (m *Migrator) locked(ctx context.Context, f func(conn *pgxpool.Conn) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock("+runnerLock+")"); err != nil {
		return err
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock("+runnerLock+")")
	return f(conn)
}

// Force records version as applied and clean without running anything, and
// every file up to it as run: the way out of a dirty database, and of one
// that skipped a migration, once it was repaired by hand. 0 records that no
// migration is applied. A Force that returns an error is to be called again.
func (m *Migrator) Force(ctx context.Context, version uint) error {
	v := int(version)
	if version == 0 {
		v = database.NilVersion
	}
	return m.locked(ctx, func(conn *pgxpool.Conn) error {
		id, err := m.beginForce(ctx, conn, version)
		if err != nil {
			return err
		}
		return finishRun(ctx, conn, id, m.m.Force(v))
	})
}

// Close gives back the connection New held; the pool stays the app's.
func (m *Migrator) Close() error {
	srcErr, dbErr := m.m.Close()
	return errors.Join(srcErr, dbErr)
}

// walk moves one migration at a time towards target, checking the
// database's state and the context before each, so a cancelled context
// stops it after the migration in progress. (golang-migrate's own
// GracefulStop races with itself under the race detector.) It runs under
// runnerLock, so golang-migrate's own lock is free when it asks.
func (m *Migrator) walk(ctx context.Context, conn *pgxpool.Conn, target uint, o upOptions) error {
	settled := false
	if err := m.keepRecord(ctx, conn); err != nil {
		return err
	}
	for {
		st, applied, err := m.number(ctx)
		if err != nil {
			return err
		}
		if st.Dirty {
			return dirtyErr(st.Version)
		}
		if st.Version > st.Latest {
			return fmt.Errorf("%w: it is at version %d, and the files end at %d", ErrAhead, st.Version, st.Latest)
		}
		if !settled { // once is enough: nobody else runs meanwhile
			if err := m.settleSkipped(ctx, conn, st.Version, o); err != nil {
				return err
			}
			settled = true
			continue // a file may have run late: the context again
		}
		if st.Version == target {
			return nil
		}
		step, id, err := m.beginStep(ctx, conn, st.Version, applied, target)
		if err != nil {
			return err
		}
		m.m.LockTimeout = lockTimeout(ctx)
		if err := finishRun(ctx, conn, id, m.m.Steps(step)); err != nil {
			var dirty gm.ErrDirty
			if errors.As(err, &dirty) {
				return dirtyErr(uint(dirty.Version))
			}
			return err
		}
	}
}

// lockTimeout is how long golang-migrate waits for its own lock.
func lockTimeout(ctx context.Context) time.Duration {
	if d, ok := ctx.Deadline(); ok {
		return time.Until(d)
	}
	return defaultLockTimeout
}

func dirtyErr(v uint) error {
	return fmt.Errorf("%w at version %d: repair it by hand, then Force(%d) if migration %d's changes are in place, or Force the version before it if they aren't", ErrDirty, v, v, v)
}
