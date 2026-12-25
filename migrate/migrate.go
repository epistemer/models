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
	"io"
	"io/fs"
	"strconv"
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
	versions map[uint]string // each version's file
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
	versions, latest, err := allVersions(src)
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

// allVersions walks the files: every version with its file's name, and the
// newest (0 when there are none).
func allVersions(src source.Driver) (map[uint]string, uint, error) {
	vs := map[uint]string{}
	v, err := src.First()
	if errors.Is(err, fs.ErrNotExist) {
		return vs, 0, nil
	}
	for err == nil {
		vs[v] = fileOf(src, v)
		var next uint
		next, err = src.Next(v)
		if err == nil {
			v = next
		}
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, 0, fmt.Errorf("migrate: reading the migrations: %w", err)
	}
	return vs, v, nil
}

// fileOf names a version by its up file, or by its down file when it has no
// other, without the direction.
func fileOf(src source.Driver, v uint) string {
	for _, read := range []func(uint) (io.ReadCloser, string, error){src.ReadUp, src.ReadDown} {
		if f, name, err := read(v); err == nil {
			f.Close()
			return fmt.Sprintf("%d_%s", v, name)
		}
	}
	return strconv.FormatUint(uint64(v), 10)
}

// Status reports the applied version, whether a failed migration left it
// dirty, the newest version in the files, and how many files up to the
// applied version never ran. It takes a second connection from the pool,
// besides the one New holds.
func (m *Migrator) Status(ctx context.Context) (Status, error) {
	return m.status(ctx, m.pool)
}

func (m *Migrator) status(ctx context.Context, db querier) (Status, error) {
	if err := ctx.Err(); err != nil {
		return Status{}, err
	}
	v, dirty, err := m.m.Version()
	if errors.Is(err, gm.ErrNilVersion) {
		return Status{Latest: m.latest}, nil
	}
	if err != nil {
		return Status{}, err
	}
	never, err := m.skipped(ctx, db, v)
	if err != nil {
		return Status{}, err
	}
	return Status{Version: v, Dirty: dirty, Latest: m.latest, Skipped: len(never)}, nil
}

// Up applies every migration not yet applied. Nothing to apply is no error.
// A file at or below the database's version that never ran there is refused
// with ErrSkipped, and nothing runs.
func (m *Migrator) Up(ctx context.Context) error {
	return m.locked(ctx, func(conn *pgxpool.Conn) error { return m.walk(ctx, conn, m.latest) })
}

// To migrates up or down to version; 0 undoes every migration and empties
// the seeds' record, since every seeded row went with the tables.
func (m *Migrator) To(ctx context.Context, version uint) error {
	if _, ok := m.versions[version]; version != 0 && !ok {
		return fmt.Errorf("migrate: no migration %d in the files", version)
	}
	return m.locked(ctx, func(conn *pgxpool.Conn) error {
		if err := m.walk(ctx, conn, version); err != nil {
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
// migration is applied.
func (m *Migrator) Force(ctx context.Context, version uint) error {
	v := int(version)
	if version == 0 {
		v = database.NilVersion
	}
	return m.locked(ctx, func(conn *pgxpool.Conn) error {
		if err := m.recordAllTo(ctx, conn, version); err != nil {
			return err
		}
		return m.m.Force(v)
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
func (m *Migrator) walk(ctx context.Context, conn *pgxpool.Conn, target uint) error {
	if err := m.keepRecord(ctx, conn); err != nil {
		return err
	}
	for {
		st, err := m.status(ctx, conn)
		if err != nil {
			return err
		}
		if st.Dirty {
			return dirtyErr(st.Version)
		}
		if st.Version > st.Latest {
			return fmt.Errorf("%w: it is at version %d, and the files end at %d", ErrAhead, st.Version, st.Latest)
		}
		if st.Skipped > 0 {
			return m.skippedErr(ctx, conn, st.Version)
		}
		if st.Version == target {
			return nil
		}
		step := 1
		if st.Version > target {
			step = -1
		} else if err := m.recordNext(ctx, conn, st.Version); err != nil {
			return err
		}
		m.m.LockTimeout = defaultLockTimeout
		if d, ok := ctx.Deadline(); ok {
			m.m.LockTimeout = time.Until(d)
		}
		if err := m.m.Steps(step); err != nil {
			var dirty gm.ErrDirty
			if errors.As(err, &dirty) {
				return dirtyErr(uint(dirty.Version))
			}
			return err
		}
	}
}

func dirtyErr(v uint) error {
	return fmt.Errorf("%w at version %d: repair it by hand, then Force(%d) if migration %d's changes are in place, or Force the version before it if they aren't", ErrDirty, v, v, v)
}
