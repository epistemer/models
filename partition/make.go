package partition

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// needed is how many partitions must be ready after today's for Work to be
// content.
const needed = 2

// ahead makes the partitions of today and of the days ahead, one a
// transaction, and returns how many are ready after today's, or -1 when today
// has none. What gave way to a lock is an error only while fewer than needed
// are ready.
func (p *Partitions) ahead(ctx context.Context, s Set) (ready int, err error) {
	ready = -1
	today := dayOf(p.clock.Now())
	for {
		done := false
		err = p.patiently(ctx, p.pool, func(tx pgx.Tx) error {
			t, err := inspect(ctx, tx, s.table)
			if err != nil {
				return err
			}
			if err := t.adopt(ctx, tx); err != nil {
				return err
			}
			if ready = t.ready(today); ready >= max(s.settings.Ahead(), needed) {
				done = true
				return nil
			}
			size := s.settings.Size()
			from, err := size.floor(today)
			if err != nil {
				return err
			}
			if n := len(t.parts); n > 0 {
				if from = t.parts[n-1].until; ready < 0 && from.After(today) {
					return schemaErr(t.name, "has later partitions and none for today")
				}
			}
			until, err := size.next(from)
			if err != nil {
				return err
			}
			return p.create(ctx, tx, t, from, until)
		})
		switch {
		case gaveWay(err) && ready >= needed:
			p.log.InfoContext(ctx, "partition: the next partition waits for a lock, and is made another time", "table", s.table, "ready", ready)
			return ready, nil
		case gaveWay(err):
			return ready, fmt.Errorf("%w: table %s has %s after today's: %w", ErrNotReady, s.table, count(ready), err)
		case err != nil || done:
			return ready, err
		}
	}
}

func count(ready int) string {
	if ready < 0 {
		return "none for today and none"
	}
	return fmt.Sprint(ready)
}

// ready is how many partitions begin after today, or -1 when none holds today.
func (t *split) ready(today time.Time) int {
	n, now := 0, false
	for _, p := range t.parts {
		if p.from.After(today) {
			n++
		}
		now = now || p.holds(today)
	}
	if !now {
		return -1
	}
	return n
}

// mostSince is the most partitions that MakeSince makes: a day typed wrong
// shouldn't make thousands.
const mostSince = 600

// gap is the last stretch of days that no partition holds, of those after day and
// before the last partition. A zero from is a stretch without a beginning.
func (t *split) gap(day time.Time) (from, until time.Time, ok bool) {
	for i := len(t.parts) - 1; i >= 0 && t.parts[i].from.After(day); i-- {
		from, until = time.Time{}, t.parts[i].from
		if i > 0 {
			from = t.parts[i-1].until
		}
		if from.Before(until) {
			return from, until, true
		}
	}
	return from, until, false
}

// since makes the partitions that are missing from day on, before the last one
// there is.
func (p *Partitions) since(ctx context.Context, s Set, day time.Time) error {
	for n := 0; ; n++ {
		done := false
		err := p.patiently(ctx, p.pool, func(tx pgx.Tx) error {
			t, err := inspect(ctx, tx, s.table)
			if err != nil {
				return err
			}
			if len(t.parts) == 0 {
				return schemaErr(t.name, "has no partition")
			}
			after, until, ok := t.gap(day)
			if !ok {
				done = true
				return nil
			}
			from, err := s.settings.Size().floor(until.AddDate(0, 0, -1))
			if err != nil {
				return err
			}
			if n == 0 && until.Sub(day)/until.Sub(from) > mostSince {
				return fmt.Errorf("partition: MakeSince %s would make more than %d partitions of table %s", day.Format(time.DateOnly), mostSince, t.name)
			}
			if from.Before(after) {
				from = after
			}
			return p.create(ctx, tx, t, from, until)
		})
		if err != nil || done {
			return err
		}
	}
}

// create makes one partition apart and attaches it. `create table ... partition of`
// would wait for every reader of the table, with every writer behind it.
func (p *Partitions) create(ctx context.Context, tx pgx.Tx, t *split, from, until time.Time) error {
	name := partName(t.name, from)
	lo, err1 := t.key.literal(from)
	hi, err2 := t.key.literal(until)
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	if err := p.lock(ctx, tx, t); err != nil {
		return fmt.Errorf("partition: making %s: %w", name, err)
	}
	var q strings.Builder
	// A partition takes its identity from the table, and its indexes when it is
	// attached.
	fmt.Fprintf(&q, "create table %s (like %s including all excluding identity excluding indexes)", quote(name), quote(t.name))
	if t.tablespace != "" {
		fmt.Fprintf(&q, " tablespace %s", quote(t.tablespace))
	}
	q.WriteString(";\n")
	for _, f := range t.follows {
		fmt.Fprintf(&q, "alter table %s add %s;\n", quote(name), f.check(from, until))
	}
	for _, i := range t.indexes {
		fmt.Fprintf(&q, "create index %s on %s %s;\n", quote(i.on(name)), quote(name), i.definition)
	}
	for _, g := range t.triggers {
		q.WriteString(g.on(name))
	}
	fmt.Fprintf(&q, "alter table %s attach partition %s for values from (%s) to (%s);\n", quote(t.name), quote(name), lo, hi)
	if _, err := tx.Exec(ctx, q.String()); err != nil {
		return fmt.Errorf("partition: making %s: %w", name, err)
	}
	if err := record(ctx, tx, t.name, part{name: name, from: from, until: until}); err != nil {
		return err
	}
	p.log.InfoContext(ctx, "partition: made", "table", t.name, "partition", name, "from", from.Format(time.DateOnly), "until", until.Format(time.DateOnly))
	return nil
}

// atOnce is the longest that attaching a partition waits for a lock while it holds
// others, and so the longest that a writer of one table waits for a writer of
// another. It is well below PostgreSQL's deadlock_timeout, a second, after which
// one of them would be ended.
const atOnce = 100 * time.Millisecond

// lock takes every lock that attaching a partition needs: the table's, and those
// of the tables that its foreign keys go to and come from. attach itself would
// take them one after the other, and hold up whoever writes the first for as long
// as somebody writes the last. Here only the first is waited for that long, with
// nothing held. One that is refused after it gives all of them back, and
// comes first in the next round: that is also the order in which the app takes
// them, if it has one.
func (p *Partitions) lock(ctx context.Context, tx pgx.Tx, t *split) error {
	wait, locks := p.lockWait(), slices.Clone(t.locks)
	for n := 0; ; n++ {
		refused := 0
		err := pgx.BeginFunc(ctx, tx, func(tx pgx.Tx) error { // a savepoint, which gives its locks back
			var until time.Time
			for i, l := range locks {
				patience := wait
				if refused = i; i == 1 {
					until = time.Now().Add(min(wait, atOnce))
				}
				if i > 0 {
					patience = time.Until(until)
				}
				if err := setLockWait(ctx, tx, patience); err != nil {
					return err
				}
				if _, err := tx.Exec(ctx, "lock table only "+l.table+" in "+l.mode+" mode"); err != nil {
					return err
				}
			}
			return nil
		})
		if err == nil {
			return setLockWait(ctx, tx, wait)
		}
		if !gaveWay(err) || refused == 0 || n == len(locks) {
			return err
		}
		l := locks[refused]
		locks = slices.Insert(slices.Delete(locks, refused, refused+1), 0, l)
	}
}

// checkName is the name of the check that holds a column to its partition's days.
func (f follow) checkName() string { return "partition_" + f.column }

// check is that constraint. PostgreSQL leaves out the partitions whose check
// a query's own dates contradict.
func (f follow) check(from, until time.Time) string {
	k, col := keyType(f.typ), quote(f.column)
	hi, _ := k.literal(until) // a date or a time always has one
	cond := fmt.Sprintf("%s < %s", col, hi)
	if !from.IsZero() {
		lo, _ := k.literal(from)
		cond = fmt.Sprintf("%s >= %s and %s", col, lo, cond)
	}
	return fmt.Sprintf("constraint %s check (%s)", quote(f.checkName()), cond)
}

// adopt records partitions that others made, such as the old table of one that
// was split late, and forgets those that are no longer there.
func (t *split) adopt(ctx context.Context, tx pgx.Tx) error {
	names := make([]string, len(t.parts))
	for i, p := range t.parts {
		if names[i] = p.name; p.state == "" {
			if err := record(ctx, tx, t.name, p); err != nil {
				return err
			}
		}
	}
	_, err := tx.Exec(ctx, `delete from partitions where parent = $1 and name <> all($2)`, t.name, names)
	return err
}

func record(ctx context.Context, tx pgx.Tx, table string, p part) error {
	_, err := tx.Exec(ctx, `insert into partitions (name, parent, from_day, until_day) values ($1, $2, $3, $4)`,
		p.name, table, pgtype.Date{Time: p.from, Valid: !p.from.IsZero()}, p.until)
	return err
}
