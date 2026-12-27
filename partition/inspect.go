package partition

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// keyType is the type of the column that a table is split by.
type keyType string

const (
	keyID   keyType = "bigint"
	keyDate keyType = "date"
	keyTime keyType = "timestamp with time zone"
)

// split is a table as the database has it.
type split struct {
	name       string
	key        keyType
	column     string // the key's
	tablespace string // the table's own, "" for the database's
	parts      []part // oldest first
	follows    []follow
	indexes    []index
	triggers   []trigger
	locks      []lock // what attaching a partition takes
}

// part is a partition. A zero from is the beginning of time.
type part struct {
	name        string
	from, until time.Time
	state       state
	tablespaces []string // where it and its indexes are
}

// state is partition_state in Schema, or unseen for a partition that the
// module hasn't recorded yet.
type state string

const (
	unseen state = ""
	open   state = "open"
	closed state = "closed"
)

type follow struct{ column, typ string }

type index struct{ name, definition string }

// trigger is one that runs once a statement. PostgreSQL gives a partition the
// table's triggers for each row, and leaves these out.
type trigger struct {
	name          string
	before, after string // its definition, around the table's name
	enabled       string // pg_trigger.tgenabled
}

// on is the SQL that puts the trigger on a partition, switched on or off as the
// table's is.
func (g trigger) on(part string) string {
	how := map[string]string{"O": "enable", "D": "disable", "A": "enable always", "R": "enable replica"}[g.enabled]
	return fmt.Sprintf("create or replace trigger %s on %s %s;\nalter table %s %s trigger %s;\n",
		strings.TrimPrefix(g.before, "CREATE TRIGGER "), quote(part), g.after, quote(part), how, quote(g.name))
}

// triggers reads those of a table or partition.
func triggers(ctx context.Context, db interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, table string) ([]trigger, error) {
	rows, err := db.Query(ctx, `
		select t.tgname, t.tgenabled::text, pg_get_triggerdef(t.oid), ' ON ' || quote_ident(n.nspname) || '.' || quote_ident(c.relname) || ' '
		from pg_trigger t join pg_class c on c.oid = t.tgrelid join pg_namespace n on n.oid = c.relnamespace
		where t.tgrelid = to_regclass($1) and not t.tgisinternal and t.tgtype & 1 = 0 order by 1`, quote(table))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (g trigger, err error) {
		var definition, on string
		if err := r.Scan(&g.name, &g.enabled, &definition, &on); err != nil {
			return g, err
		}
		var ok bool
		if g.before, g.after, ok = strings.Cut(definition, on); !ok {
			return g, fmt.Errorf("partition: the trigger %s of table %s can't be read: %s", g.name, table, definition)
		}
		return g, nil
	})
}

// lock is a lock on a table, whose name is as SQL writes it.
type lock struct{ table, mode string }

// on is the index's name on a partition.
func (i index) on(part string) string { return part + "_" + i.name }

func (p part) holds(day time.Time) bool { return !p.from.After(day) && day.Before(p.until) }

func schemaErr(table, format string, args ...any) error {
	return fmt.Errorf("%w: table %s %s", ErrSchema, table, fmt.Sprintf(format, args...))
}

// check holds the database against New's tables.
func (p *Partitions) check(ctx context.Context) error {
	return p.alone(ctx, p.pool, func(tx pgx.Tx) error {
		var there bool
		if err := tx.QueryRow(ctx, `select to_regclass('partition_dates') is not null`).Scan(&there); err != nil {
			return err
		}
		if !there {
			return fmt.Errorf("%w: it has no table partition_dates; copy partition.Schema into a migration", ErrSchema)
		}
		rows, err := tx.Query(ctx, `select parent from partition_dates union select parent from partition_indexes order by 1`)
		if err != nil {
			return err
		}
		declared, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		var errs []error
		seen := map[string]bool{}
		for _, s := range p.sets {
			if seen[s.table] {
				errs = append(errs, fmt.Errorf("partition: New has table %s twice", s.table))
			}
			seen[s.table] = true
			if _, err := inspect(ctx, tx, s.table); err != nil {
				errs = append(errs, err)
			}
		}
		for _, d := range declared {
			if err := tx.QueryRow(ctx, `select to_regclass($1) is not null`, quote(d)).Scan(&there); err != nil {
				return err
			}
			if there && !seen[d] {
				errs = append(errs, schemaErr(d, "is declared by a migration and isn't given to New, so nobody would make its partitions"))
			}
		}
		return errors.Join(errs...)
	})
}

// inspect reads a table and its partitions from PostgreSQL's catalog, or
// returns ErrSchema when the module can't work with it. The session's time zone
// is UTC and its dates are ISO's.
func inspect(ctx context.Context, tx pgx.Tx, name string) (*split, error) {
	s := &split{name: name}
	var oid uint32
	var strategy string
	var columns int
	var hasDefault bool
	err := tx.QueryRow(ctx, `
		select c.oid, coalesce(k.partstrat::text, ''), coalesce(k.partnatts, 0), coalesce(k.partdefid, 0) <> 0,
			coalesce(a.attname, ''), coalesce(format_type(a.atttypid, null), ''), coalesce(s.spcname, '')
		from pg_class c
		left join pg_partitioned_table k on k.partrelid = c.oid
		left join pg_attribute a on a.attrelid = c.oid and a.attnum = k.partattrs[0]
		left join pg_tablespace s on s.oid = c.reltablespace
		where c.oid = to_regclass($1)`, quote(name)).
		Scan(&oid, &strategy, &columns, &hasDefault, &s.column, &s.key, &s.tablespace)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil, schemaErr(name, "isn't there")
	case err != nil:
		return nil, err
	case strategy == "":
		return nil, schemaErr(name, "isn't partitioned")
	case strategy != "r":
		return nil, schemaErr(name, "isn't partitioned by range")
	case columns != 1:
		return nil, schemaErr(name, "is split by %d columns, not by one", columns)
	case s.column == "":
		return nil, schemaErr(name, "is split by an expression, not by a column")
	case !slices.Contains([]keyType{keyID, keyDate, keyTime}, s.key):
		return nil, schemaErr(name, "is split by %s, a %s; it takes a date, a timestamptz, or a bigint from dated_id", s.column, s.key)
	case hasDefault:
		return nil, schemaErr(name, "has a default partition, which would hold up every writer while a partition is made")
	}

	rows, err := tx.Query(ctx, `select d.name, coalesce(format_type(a.atttypid, null), '') from partition_dates d
		left join pg_attribute a on a.attrelid = $2 and a.attname = d.name and a.attnum > 0 and not a.attisdropped
		where d.parent = $1 order by 1`, name, oid)
	if err != nil {
		return nil, err
	}
	if s.follows, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (f follow, err error) { return f, r.Scan(&f.column, &f.typ) }); err != nil {
		return nil, err
	}
	for _, f := range s.follows {
		if t := keyType(f.typ); t != keyDate && t != keyTime {
			return nil, schemaErr(name, "has partition_follow for %q, which is no date or timestamptz column of it", f.column)
		}
		if len(f.checkName()) > 63 {
			return nil, schemaErr(name, "has partition_follow for %q, whose check would have a name longer than PostgreSQL's 63 bytes", f.column)
		}
	}

	rows, err = tx.Query(ctx, `select name, definition from partition_indexes where parent = $1 order by 1`, name)
	if err != nil {
		return nil, err
	}
	if s.indexes, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (i index, err error) { return i, r.Scan(&i.name, &i.definition) }); err != nil {
		return nil, err
	}
	// PostgreSQL cuts a longer name off, and two could then be one.
	if n := partName(name, epoch); len(n) > 63 {
		return nil, schemaErr(name, "gives its partitions names longer than PostgreSQL's 63 bytes")
	} else {
		for _, i := range s.indexes {
			if len(i.on(n)) > 63 {
				return nil, schemaErr(name, "gives the index %s on its partitions a name longer than PostgreSQL's 63 bytes", i.name)
			}
		}
	}

	if s.triggers, err = triggers(ctx, tx, name); err != nil {
		return nil, err
	}

	// attach locks both sides of a foreign key against writers, and each partition of
	// the side that is referred to: the catalog has a key of its own for each.
	rows, err = tx.Query(ctx, `
		select l.tab::regclass::text, case when bool_or(l.fk) then 'share row exclusive' else 'share update exclusive' end
		from (select $1::oid as tab, false as fk
			union all select case conrelid when $1 then confrelid else conrelid end, true
			from pg_constraint where contype = 'f' and (conrelid = $1 or confrelid = $1 and conparentid = 0)) l
		group by l.tab order by l.tab`, oid)
	if err != nil {
		return nil, err
	}
	if s.locks, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (l lock, err error) { return l, r.Scan(&l.table, &l.mode) }); err != nil {
		return nil, err
	}

	rows, err = tx.Query(ctx, `
		select c.relname, pg_get_expr(c.relpartbound, c.oid), coalesce(p.state::text, ''),
			(select array_agg(distinct s.spcname::text) from (select c.reltablespace union all
					select x.reltablespace from pg_index y join pg_class x on x.oid = y.indexrelid where y.indrelid = c.oid) r (id)
				join pg_tablespace s on s.oid = case r.id when 0 then (select dattablespace from pg_database where datname = current_database()) else r.id end)
		from pg_inherits i join pg_class c on c.oid = i.inhrelid
		left join partitions p on p.name = c.relname and p.parent = $2
		where i.inhparent = $1 and not i.inhdetachpending`, oid, name)
	if err != nil {
		return nil, err
	}
	var bound string
	var p part
	_, err = pgx.ForEachRow(rows, []any{&p.name, &bound, &p.state, &p.tablespaces}, func() error {
		var err error
		if p.from, p.until, err = s.key.bounds(bound); err != nil {
			return schemaErr(name, "has the partition %s %s: %v", p.name, bound, err)
		}
		s.parts = append(s.parts, p)
		return nil
	})
	slices.SortFunc(s.parts, func(a, b part) int { return a.until.Compare(b.until) })
	return s, err
}

var rangeBound = regexp.MustCompile(`^FOR VALUES FROM \((.+)\) TO \((.+)\)$`)

// bounds reads a partition's days from PostgreSQL's text of its range.
func (k keyType) bounds(text string) (from, until time.Time, err error) {
	m := rangeBound.FindStringSubmatch(text)
	if m == nil {
		return from, until, errors.New("not a range")
	}
	if m[1] != "MINVALUE" {
		if from, err = k.day(m[1]); err != nil {
			return from, until, err
		}
	}
	if m[2] == "MAXVALUE" {
		return from, until, errors.New("no partition can follow one without an end")
	}
	until, err = k.day(m[2])
	return from, until, err
}

func (k keyType) day(literal string) (time.Time, error) {
	text := strings.Trim(literal, "'")
	var day time.Time
	var ok bool
	switch k {
	case keyID:
		n, err := strconv.ParseInt(text, 10, 64)
		if day, ok = idDay(n); err != nil || !ok {
			return day, fmt.Errorf("%s isn't the first id of a day, as dated_id_floor gives it", text)
		}
	case keyDate:
		d, err := time.Parse(time.DateOnly, text)
		if day = d; err != nil {
			return day, fmt.Errorf("%s isn't a day", text)
		}
	case keyTime:
		d, err := time.Parse("2006-01-02 15:04:05-07", text)
		if day = d.UTC(); err != nil || !day.Equal(dayOf(day)) {
			return day, fmt.Errorf("%s isn't midnight in UTC", text)
		}
	}
	return day, nil
}

// literal is day as SQL writes the first key of it.
func (k keyType) literal(day time.Time) (string, error) {
	switch k {
	case keyID:
		id, err := floorID(day)
		return strconv.FormatInt(id, 10), err
	case keyTime:
		return "'" + day.Format(time.DateOnly) + " 00:00:00+00'", nil
	}
	return "'" + day.Format(time.DateOnly) + "'", nil
}

// partName is the name of the partition of a table that begins on from.
func partName(table string, from time.Time) string { return table + "_" + from.Format("2006_01_02") }
