// Package partition splits an app's large PostgreSQL tables by date: it makes the
// partitions ahead of time and closes old ones, by settings that admins change
// (amendment A15, docs/partition.md).
//
// The migration is the declaration. It copies Schema once, creates the table
// with `partition by range`, and says what SQL has no words for:
//
//	create table orders (id bigint primary key, ...) partition by range (id);
//	select partition_follow('orders', 'placed_at');
//	select partition_while_open('orders', 'waiting', '(state, placed_at)');
//
// Go names the table and gives it its settings:
//
//	var Orders = partition.Declare(models.OrderTable)
//
//	parts, err := partition.New(ctx, pool, cfg, Orders.With(ordersSettings))
//
// New makes the partitions that are missing, so the app serves with them. A
// scheduled job calls Work, which makes the next ones and, in the quiet hours,
// closes the old.
//
// A table is split by one column: a date, a timestamptz, or a bigint that
// carries its day, which dated_id in Schema gives. The bigint is for a table that
// others refer to, since its key stays one column. Bounds are midnights in UTC.
//
// A closed partition still takes every change. Partitions don't leave the
// database: that is the module's second half, and isn't built.
package partition

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/table"
)

var (
	// ErrSchema: the database isn't as the app declares it. The error says in what.
	ErrSchema = errors.New("partition: the database isn't as declared")
	// ErrNotReady: a table has no partition for today, or fewer than two for the
	// days after it, and the ones that are missing couldn't be made. Rows that find
	// no partition are refused, so somebody should look.
	ErrNotReady = errors.New("partition: partitions are missing")
)

// Table is a split table of the app, declared once with Declare.
type Table struct{ name table.Name }

// Declare names a table that the migrations split. It panics on the zero
// Name.
func Declare(t table.Name) *Table {
	if t == (table.Name{}) {
		panic("partition: Declare of no table")
	}
	return &Table{t}
}

// Name is the table's name.
func (t *Table) Name() table.Name { return t.name }

// With gives the table its settings, for New. nil stands for every default.
func (t *Table) With(s Settings) Set {
	if s == nil {
		s = defaults{}
	}
	return Set{t.name.String(), s}
}

// Set is a table with its settings, an Option of New.
type Set struct {
	table    string
	settings Settings
}

func (s Set) apply(o *options) { o.sets = append(o.sets, s) }

// Partitions keeps the partitions of an app's tables.
type Partitions struct {
	pool  *pgxpool.Pool
	cfg   Config
	sets  []Set
	clock Clock
	log   *slog.Logger
}

// New checks that the database is as the tables are declared, or returns
// ErrSchema, and makes the partitions that are missing. It fails when a
// table has none for today and it can't be made. cfg may be nil, for every default.
//
// Every table that a migration calls partition_follow or partition_while_open
// for must be among them: nobody else makes its partitions.
func New(ctx context.Context, pool *pgxpool.Pool, cfg Config, opts ...Option) (*Partitions, error) {
	var o options
	for _, opt := range opts {
		if opt != nil {
			opt.apply(&o)
		}
	}
	if cfg == nil {
		cfg = defaults{}
	}
	if o.clock == nil {
		o.clock = systemClock{}
	}
	if o.log == nil {
		o.log = slog.Default()
	}
	p := &Partitions{pool: pool, cfg: cfg, sets: o.sets, clock: o.clock, log: o.log}
	if err := p.check(ctx); err != nil {
		return nil, err
	}
	for _, s := range p.sets {
		ready, err := p.ahead(ctx, s)
		if err != nil && (ready < 0 || !errors.Is(err, ErrNotReady)) {
			return nil, err
		}
		if err != nil {
			p.log.WarnContext(ctx, "partition: not all partitions could be made at start", "table", s.table, "ready", ready, "err", err)
		}
	}
	return p, p.warnOfLocks(ctx)
}

// Work does all that is due: it makes the partitions of the days ahead, and in
// the quiet hours closes the old ones. It is safe to call at any time, and
// twice at once; an app calls it from a job, every hour. What had to give way
// to somebody who reads or writes is left for the next call, which isn't an
// error; ErrNotReady is.
func (p *Partitions) Work(ctx context.Context) error {
	var errs []error
	for _, s := range p.sets {
		if _, err := p.ahead(ctx, s); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, p.close(ctx))
	return errors.Join(errs...)
}

// MakeSince makes the partitions that are missing from day on, before a
// table's first one and between those there are, for old rows that are about to be
// loaded. The rows of today need no call.
func (p *Partitions) MakeSince(ctx context.Context, t *Table, day time.Time) error {
	for _, s := range p.sets {
		if s.table == t.name.String() {
			return p.since(ctx, s, dayOf(day))
		}
	}
	return fmt.Errorf("partition: %s isn't one of New's tables", t.name)
}

// beginner is the pool, or a connection of it.
type beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// tries is how often a step that gave way to a lock is tried in one call.
const tries = 5

// queued is the longest that a step waits for a lock that others would have to queue
// behind: PostgreSQL lets nobody past who waits for one, so they wait as
// long. It is also far below deadlock_timeout, a second, after which one of
// them would be ended.
const queued = 100 * time.Millisecond

// patiently runs one step in a transaction that waits no longer than queued for
// a lock, and tries it again a few times, lock_wait apart.
func (p *Partitions) patiently(ctx context.Context, db beginner, step func(tx pgx.Tx) error) error {
	for n := 1; ; n++ {
		err := pgx.BeginFunc(ctx, db, step)
		if !gaveWay(err) || n == tries {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.lockWait()):
		}
	}
}

// alone is patiently while nobody else makes partitions.
func (p *Partitions) alone(ctx context.Context, db beginner, step func(tx pgx.Tx) error) error {
	return p.patiently(ctx, db, func(tx pgx.Tx) error {
		// The makers wait for each other, however long that is.
		if _, err := tx.Exec(ctx, `select set_config('lock_timeout', '0', true), set_config('timezone', 'UTC', true), set_config('datestyle', 'ISO', true)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock($1)`, makerKey); err != nil {
			return err
		}
		if err := setLockTimeout(ctx, tx, queued); err != nil {
			return err
		}
		return step(tx)
	})
}

// lockWait is the setting, and never 0, which PostgreSQL takes for ever.
func (p *Partitions) lockWait() time.Duration {
	return max(p.cfg.PartitionsLockWait(), time.Millisecond)
}

// setLockTimeout sets how long the transaction's next statements wait for a lock.
func setLockTimeout(ctx context.Context, tx pgx.Tx, wait time.Duration) error {
	_, err := tx.Exec(ctx, `select set_config('lock_timeout', $1, true)`, fmt.Sprint(max(wait.Milliseconds(), 1)))
	return err
}

// The advisory locks: one for whoever makes partitions, one for whoever closes
// them.
const (
	makerKey  int64 = 0x706172746974696f // "partitio"
	closerKey int64 = makerKey + 1
)

// gaveWay reports whether err is a lock that wasn't given in time, or a
// transaction that PostgreSQL ended since it and another waited for each other.
func gaveWay(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && (pe.Code == "55P03" || pe.Code == "40P01")
}

func quote(name string) string { return pgx.Identifier{name}.Sanitize() }
