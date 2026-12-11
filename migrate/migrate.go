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
	versions map[uint]bool
}

// Status is where a database stands against the files.
type Status struct {
	Version uint // 0: none applied
	Dirty   bool
	Latest  uint // the newest version in the files
}

// Current reports a clean database at Latest.
func (s Status) Current() bool { return !s.Dirty && s.Version == s.Latest }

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

// allVersions walks the files: every version, and the newest (0 when
// there are none).
func allVersions(src source.Driver) (map[uint]bool, uint, error) {
	vs := map[uint]bool{}
	v, err := src.First()
	if errors.Is(err, fs.ErrNotExist) {
		return vs, 0, nil
	}
	for err == nil {
		vs[v] = true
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

// Status reports the applied version, whether a failed migration left it
// dirty, and the newest version in the files.
func (m *Migrator) Status(ctx context.Context) (Status, error) {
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
	return Status{Version: v, Dirty: dirty, Latest: m.latest}, nil
}

// Up applies every migration not yet applied. Nothing to apply is no error.
func (m *Migrator) Up(ctx context.Context) error {
	return m.locked(ctx, func(*pgxpool.Conn) error { return m.walk(ctx, m.latest) })
}

// To migrates up or down to version; 0 undoes every migration and empties
// the seeds' record, since every seeded row went with the tables.
func (m *Migrator) To(ctx context.Context, version uint) error {
	if version != 0 && !m.versions[version] {
		return fmt.Errorf("migrate: no migration %d in the files", version)
	}
	return m.locked(ctx, func(*pgxpool.Conn) error {
		if err := m.walk(ctx, version); err != nil {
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

// Force records version as applied and clean without running anything:
// the way out of a dirty database once it was repaired by hand. 0 records
// that no migration is applied.
func (m *Migrator) Force(ctx context.Context, version uint) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v := int(version)
	if version == 0 {
		v = database.NilVersion
	}
	return m.m.Force(v)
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
func (m *Migrator) walk(ctx context.Context, target uint) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		st, err := m.Status(ctx)
		if err != nil {
			return err
		}
		if st.Dirty {
			return dirtyErr(st.Version)
		}
		if st.Version > st.Latest {
			return fmt.Errorf("%w: it is at version %d, and the files end at %d", ErrAhead, st.Version, st.Latest)
		}
		if st.Version == target {
			return nil
		}
		step := 1
		if st.Version > target {
			step = -1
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
