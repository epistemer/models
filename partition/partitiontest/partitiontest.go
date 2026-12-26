// Package partitiontest checks an app's split tables and its queries of them,
// on a migrated test database, such as migratetest's.
package partitiontest

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/partition"
)

// Check takes the app's tables through their life on the test's own database:
// it makes their partitions, closes one and opens the next months, by the
// module's own defaults. It fails the test when a table isn't one that the
// module can split, or an index of partition_while_open can't be built.
func Check(t testing.TB, pool *pgxpool.Pool, tables ...*partition.Table) {
	t.Helper()
	clock := &clock{now: time.Now()}
	opts := []partition.Option{partition.WithClock(clock), partition.WithLogger(slog.New(slog.DiscardHandler))}
	for _, tb := range tables {
		opts = append(opts, tb.With(nil))
	}
	p, err := partition.New(t.Context(), pool, always{}, opts...)
	if err != nil {
		t.Fatalf("partitiontest: %v", err)
	}
	// Far enough for today's partition to be due.
	clock.now = clock.now.AddDate(0, 2, partition.DefaultCloseAfterDays)
	if err := p.Work(t.Context()); err != nil {
		t.Fatalf("partitiontest: %v", err)
	}
	for _, tb := range tables {
		var closed int
		err := pool.QueryRow(t.Context(), `select count(*) from partitions where parent = $1 and state = 'closed'`, tb.Name().String()).Scan(&closed)
		if err != nil || closed == 0 {
			t.Errorf("partitiontest: table %s: no partition could be closed: %v", tb.Name(), err)
		}
	}
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

// always has quiet hours all day.
type always struct{}

func (always) PartitionsQuietHours() string        { return "00:00-00:00" }
func (always) PartitionsQuietZone() *time.Location { return time.UTC }
func (always) PartitionsLockWait() time.Duration   { return partition.DefaultLockWait }

// AtMost runs fn in a transaction, which it rolls back, and fails the test when
// fn locked more than n partitions of one table. A query that forgets to say
// which days it is about is right in every test, and slow only once there are
// years of partitions: this finds it on the first day. A query that names only
// a column of partition_follow fails too: PostgreSQL reads no other partition for
// it, and still locks them all.
//
// What waits for the commit, deferred triggers and foreign keys, runs when fn has
// ended, and counts too. So fn does all that such a check asks for.
//
// It judges the queries of fn, whose plans know their values, and not the plan
// that PostgreSQL may keep after a query's fifth run, which locks every
// partition whatever the query says. Queries inside a function in SQL are
// planned the same way here.
//
// The table needs more than n+1 partitions, or the test would prove nothing: it
// fails then too. partition.New's defaults make four.
func AtMost(t testing.TB, pool *pgxpool.Pool, n int, fn func(tx pgx.Tx) error) {
	t.Helper()
	ctx := t.Context()
	rollback := errors.New("the end of the test")
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `set local plan_cache_mode = force_custom_plan`); err != nil {
			return err
		}
		if err := fn(tx); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `set constraints all immediate`); err != nil {
			return fmt.Errorf("at commit: %w", err)
		}
		locked, err := lockedPartitions(ctx, tx)
		if err != nil {
			return err
		}
		if len(locked) == 0 {
			t.Errorf("partitiontest: the transaction touched no partitioned table")
		}
		for _, l := range locked {
			if l.all <= n+1 {
				t.Errorf("partitiontest: table %s has only %d partitions; it needs more than %d for AtMost(%d) to prove anything", l.table, l.all, n+1, n)
			}
			if len(l.names) > n {
				t.Errorf("partitiontest: %d partitions of %s were locked, and %d at most were expected: %s; name the days by the column it is split by in each query of it, as in id >= dated_id_floor(day)", len(l.names), l.table, n, shorten(l.names))
			}
		}
		return rollback
	})
	if err != nil && !errors.Is(err, rollback) {
		t.Errorf("partitiontest: %v", err)
	}
}

type locked struct {
	table string
	names []string
	all   int
}

// lockedPartitions lists the split tables that the transaction has locked,
// with those of their partitions that it locked too.
func lockedPartitions(ctx context.Context, tx pgx.Tx) ([]locked, error) {
	rows, err := tx.Query(ctx, `
		with mine as (select distinct relation from pg_locks where locktype = 'relation' and pid = pg_backend_pid()
			and database = (select oid from pg_database where datname = current_database()))
		select p.relname, coalesce(array_agg(c.relname::text order by c.relname) filter (where m.relation is not null), '{}'), count(c.oid)
		from pg_class p
		join mine on mine.relation = p.oid
		left join pg_inherits i on i.inhparent = p.oid
		left join pg_class c on c.oid = i.inhrelid
		left join mine m on m.relation = c.oid
		where p.relkind = 'p' group by p.oid, p.relname order by 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (l locked, err error) { return l, r.Scan(&l.table, &l.names, &l.all) })
}

func shorten(names []string) string {
	if len(names) <= 5 {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:4], ", "), len(names)-4)
}
