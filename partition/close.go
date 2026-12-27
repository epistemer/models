package partition

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// close does what waits for the quiet hours, one partition at a time, and stops
// when they end: it closes the partitions that are due, moves closed ones to
// close_to, and gives those that others made the checks of partition_follow and
// the table's triggers.
func (p *Partitions) close(ctx context.Context) error {
	if ok, err := quiet(p.cfg, p.clock.Now()); err != nil || !ok {
		return err
	}
	conn, err := p.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var mine bool
	if err := conn.QueryRow(ctx, `select pg_try_advisory_lock($1)`, closerKey).Scan(&mine); err != nil || !mine {
		return err
	}
	c := &closer{Partitions: p, conn: conn}
	defer c.unlock(ctx)
	// Neither drop index concurrently nor vacuum runs in a transaction, so the
	// waits are the session's, and are put back at the end. Nobody who reads or
	// writes queues behind these two or behind the reading of a new check, so they wait
	// for lock_wait.
	if err := conn.QueryRow(ctx, `select current_setting('lock_timeout'), current_setting('statement_timeout')`).Scan(&c.lock, &c.statement); err != nil {
		return err
	}
	if err := c.waits(ctx, fmt.Sprint(p.lockWait().Milliseconds()), "0"); err != nil {
		return err
	}
	var errs []error
	for _, s := range p.sets {
		errs = append(errs, c.table(ctx, s))
	}
	return errors.Join(errs...)
}

type closer struct {
	*Partitions
	conn            *pgxpool.Conn
	lock, statement string // the session's own timeouts
}

func (c *closer) waits(ctx context.Context, lock, statement string) error {
	_, err := c.conn.Exec(ctx, `select set_config('lock_timeout', $1, false), set_config('statement_timeout', $2, false)`, lock, statement)
	return err
}

// unlock gives the connection back as it was. One that can't be put back is
// closed, which gives up its lock too.
func (c *closer) unlock(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	err := c.waits(ctx, c.lock, c.statement)
	if err == nil {
		_, err = c.conn.Exec(ctx, `select pg_advisory_unlock($1)`, closerKey)
	}
	if err != nil {
		c.conn.Conn().Close(ctx)
	}
}

func (c *closer) table(ctx context.Context, s Set) error {
	var t *split
	err := c.alone(ctx, c.conn, func(tx pgx.Tx) (err error) {
		t, err = inspect(ctx, tx, s.table)
		return err
	})
	if err != nil {
		return err
	}
	due := time.Time{} // partitions that end by then are closed
	if days := s.settings.CloseAfterDays(); days > 0 {
		due = dayOf(c.clock.Now()).AddDate(0, 0, -days)
	}
	var errs []error
	for _, part := range t.parts {
		if ok, err := quiet(c.cfg, c.clock.Now()); err != nil || !ok || ctx.Err() != nil {
			return errors.Join(append(errs, err, ctx.Err())...)
		}
		if err := c.part(ctx, t, part, s.settings.CloseTo(), !part.until.After(due)); gaveWay(err) {
			c.log.InfoContext(ctx, "partition: closing waits for a lock, and is gone on with another time", "table", t.name, "partition", part.name)
		} else if err != nil {
			errs = append(errs, fmt.Errorf("partition: closing %s: %w", part.name, err))
		}
	}
	return errors.Join(errs...)
}

// part does what is due for one partition. Each step can be cut off and done
// again.
func (c *closer) part(ctx context.Context, t *split, p part, to string, due bool) error {
	if err := c.follow(ctx, t, p); err != nil {
		return err
	}
	if err := c.guard(ctx, t, p); err != nil {
		return err
	}
	if p.state == open && due {
		for _, i := range t.indexes {
			if _, err := c.conn.Exec(ctx, "drop index concurrently if exists "+quote(i.on(p.name))); err != nil {
				return err
			}
		}
		if _, err := c.conn.Exec(ctx, "vacuum (freeze, analyze) "+quote(p.name)); err != nil {
			return err
		}
		if _, err := c.conn.Exec(ctx, `update partitions set state = $2, closed_at = $3 where name = $1`, p.name, closed, c.clock.Now()); err != nil {
			return err
		}
		p.state = closed
		c.log.InfoContext(ctx, "partition: closed", "table", t.name, "partition", p.name)
	}
	if p.state == closed && to != "" && slices.ContainsFunc(p.tablespaces, func(is string) bool { return is != to }) {
		return c.move(ctx, t, p, to)
	}
	return nil
}

// briefly runs SQL that locks a partition against its readers or writers, and
// that is quick once it has the lock.
func (c *closer) briefly(ctx context.Context, sql string) error {
	return c.patiently(ctx, c.conn, func(tx pgx.Tx) error {
		if err := setLockTimeout(ctx, tx, queued); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, sql)
		return err
	})
}

// follow gives a partition that others made the checks it lacks. Reading its
// rows blocks nobody.
func (c *closer) follow(ctx context.Context, t *split, p part) error {
	for _, f := range t.follows {
		var there, valid bool
		err := c.conn.QueryRow(ctx, `select count(*) > 0, coalesce(bool_and(convalidated), false) from pg_constraint where conrelid = to_regclass($1) and conname = $2`,
			quote(p.name), f.checkName()).Scan(&there, &valid)
		if err == nil && !there {
			err = c.briefly(ctx, fmt.Sprintf("alter table %s add %s not valid", quote(p.name), f.check(p.from, p.until)))
		}
		if err == nil && !valid {
			_, err = c.conn.Exec(ctx, fmt.Sprintf("alter table %s validate constraint %s", quote(p.name), quote(f.checkName())))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// guard gives a partition the triggers of the table as they are now: others may
// have made it, or a migration changed one since.
func (c *closer) guard(ctx context.Context, t *split, p part) error {
	if len(t.triggers) == 0 {
		return nil
	}
	has, err := triggers(ctx, c.conn, p.name)
	if err != nil {
		return err
	}
	for _, g := range t.triggers {
		if !slices.Contains(has, g) {
			if err := c.briefly(ctx, g.on(p.name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// move takes a closed partition and its indexes to a tablespace. PostgreSQL
// locks the partition while it copies the files.
func (c *closer) move(ctx context.Context, t *split, p part, to string) error {
	err := c.patiently(ctx, c.conn, func(tx pgx.Tx) error {
		if err := setLockTimeout(ctx, tx, queued); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, fmt.Sprintf("alter table %s set tablespace %s", quote(p.name), quote(to))); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select c.relname from pg_index i join pg_class c on c.oid = i.indexrelid where i.indrelid = to_regclass($1)`, quote(p.name))
		if err != nil {
			return err
		}
		names, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, n := range names {
			if _, err := tx.Exec(ctx, fmt.Sprintf("alter index %s set tablespace %s", quote(n), quote(to))); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		c.log.InfoContext(ctx, "partition: moved", "table", t.name, "partition", p.name, "tablespace", to)
	}
	return err
}

// warnOfLocks says so when PostgreSQL's table of locks can't hold what the
// pool's connections would take together, should each open every partition at once.
func (p *Partitions) warnOfLocks(ctx context.Context) error {
	names := make([]string, len(p.sets))
	for i, s := range p.sets {
		names[i] = s.table
	}
	var room, each int64
	err := p.pool.QueryRow(ctx, `
		select current_setting('max_locks_per_transaction')::bigint * (current_setting('max_connections')::bigint + current_setting('max_prepared_transactions')::bigint),
			(select count(*) from partitions p join pg_class c on c.oid = to_regclass(quote_ident(p.name)) where p.parent = any($1))
			+ (select count(*) from partitions p join pg_index i on i.indrelid = to_regclass(quote_ident(p.name)) where p.parent = any($1))`, names).Scan(&room, &each)
	if err != nil {
		return err
	}
	if most := each * int64(p.pool.Config().MaxConns); most > room {
		p.log.WarnContext(ctx, "partition: PostgreSQL has room for fewer locks than the pool's connections may need; raise max_locks_per_transaction",
			"locks", most, "room", room)
	}
	return nil
}
