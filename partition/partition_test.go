package partition_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/epistemer/models/partition"
	"github.com/epistemer/models/partition/partitiontest"
	"github.com/epistemer/models/table"
)

// url is the server the database tests use; they skip without it. CI sets
// it on Linux.
var url = os.Getenv("MODELS_TEST_DATABASE_URL")

// The toy shop: orders are found by an id that carries its day, lines refer to
// them, and visits are only ever added.
const shop = `
create type order_state as enum ('waiting', 'paid', 'returned');
create table customers (id bigint primary key);
create sequence orders_seq;
create table orders (
    id          bigint primary key,
    customer_id bigint not null references customers,
    placed_at   timestamptz not null,
    state       order_state not null default 'waiting',
    note        text not null default '' check (note <> 'no'),
    words       tsvector generated always as (to_tsvector('simple', note)) stored
) partition by range (id);
create index orders_customer on orders (customer_id, placed_at desc);
select partition_follow('orders', 'placed_at');
select partition_while_open('orders', 'waiting', '(placed_at) where state = ''waiting''');
create table order_lines (
    order_id bigint not null references orders,
    no       int not null,
    primary key (order_id, no)
);
create table visits (
    day     date not null,
    page    text not null,
    seen_at timestamptz not null default now(),
    id      bigint generated always as identity
) partition by range (day);
create index visits_page on visits (page, day);
select partition_follow('visits', 'seen_at');
insert into customers select generate_series(1, 3);
`

var (
	orders = partition.Declare(table.Of("orders"))
	visits = partition.Declare(table.Of("visits"))
)

// database returns a pool on a new database holding Schema and sql, dropped at
// cleanup.
func database(t *testing.T, sql string) *pgxpool.Pool {
	t.Helper()
	if url == "" {
		t.Skip("MODELS_TEST_DATABASE_URL isn't set")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	b := make([]byte, 6)
	rand.Read(b)
	name := "partition_test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), url)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close(context.Background())
		c.Exec(context.Background(), "drop database "+name+" with (force)")
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	cfg.MaxConns = 8
	// The module sets what it needs itself: an app's sessions may be anywhere.
	cfg.ConnConfig.RuntimeParams["timezone"] = "Asia/Kolkata" // half an hour off
	cfg.ConnConfig.RuntimeParams["datestyle"] = "SQL, DMY"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	for _, q := range []string{partition.Schema, sql} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

// clock is a clock that a test sets.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *clock) set(s string)   { c.mu.Lock(); defer c.mu.Unlock(); c.now = at(s) }

func at(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t
}

// settings are a table's, and shared the rest, as a test wants them.
type settings struct {
	size         partition.Size
	ahead, after int
	to           string
}

func (s *settings) Size() partition.Size { return s.size }
func (s *settings) Ahead() int           { return s.ahead }
func (s *settings) CloseAfterDays() int  { return s.after }
func (s *settings) CloseTo() string      { return s.to }

func monthly() *settings { return &settings{size: partition.Month, ahead: 3, after: 90} }

type shared struct {
	quiet string
	zone  *time.Location
	wait  time.Duration
}

func (s *shared) PartitionsQuietHours() string        { return s.quiet }
func (s *shared) PartitionsQuietZone() *time.Location { return s.zone }
func (s *shared) PartitionsLockWait() time.Duration   { return s.wait }

func quick() *shared {
	return &shared{quiet: "02:00-05:00", zone: time.UTC, wait: 50 * time.Millisecond}
}

func open(t *testing.T, pool *pgxpool.Pool, cfg partition.Config, opts ...partition.Option) *partition.Partitions {
	t.Helper()
	p, err := partition.New(t.Context(), pool, cfg, append(opts, partition.WithLogger(slog.New(slog.DiscardHandler)))...)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func work(t *testing.T, p *partition.Partitions) {
	t.Helper()
	if err := p.Work(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func exec(t *testing.T, db interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}, sql string, args ...any) {
	t.Helper()
	if _, err := db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// texts runs a query of one text column.
func texts(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) []string {
	t.Helper()
	rows, err := pool.Query(t.Context(), sql, args...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return got
}

func list(t *testing.T, pool *pgxpool.Pool, table string) []string {
	t.Helper()
	return texts(t, pool, `select concat_ws(' ', to_char(from_day, 'YYYY-MM-DD'), to_char(until_day, 'YYYY-MM-DD'), state) from partitions where parent = $1 order by until_day`, table)
}

func want(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got\n  %s\nwant\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

const place = `insert into orders (id, customer_id, placed_at) values (dated_id($1, 'orders_seq'), 1, $1) returning id`

func placed(t *testing.T, pool *pgxpool.Pool, when string) (id int64) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), place, at(when)).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func code(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return fmt.Sprint(err)
}

// TestMaking: New makes today's partition and those ahead, Work the next ones
// as time goes on, and each row finds its own.
func TestMaking(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-01-31 23:30")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(&settings{size: partition.Week, ahead: 2}))
	want(t, list(t, pool, "orders"), "2026-01-01 2026-02-01 open", "2026-02-01 2026-03-01 open", "2026-03-01 2026-04-01 open", "2026-04-01 2026-05-01 open")
	want(t, list(t, pool, "visits"), "2026-01-26 2026-02-02 open", "2026-02-02 2026-02-09 open", "2026-02-09 2026-02-16 open")

	id := placed(t, pool, "2026-01-31 23:59")
	next := placed(t, pool, "2026-02-01 00:00")
	if id >= next || next > 1<<53 {
		t.Errorf("ids %d and %d", id, next)
	}
	want(t, texts(t, pool, `select tableoid::regclass::text from orders order by id`), "orders_2026_01_01", "orders_2026_02_01")
	want(t, texts(t, pool, `select dated_id_day($1)::text`, next), "01/02/2026") // the session's own datestyle

	work(t, p) // nothing is due
	c.set("2026-02-01 00:10")
	work(t, p)
	if got := list(t, pool, "orders"); len(got) != 5 || got[4] != "2026-05-01 2026-06-01 open" {
		t.Errorf("a month later: %v", got)
	}
	// Half a year with nobody there: no month is left out.
	c.set("2026-08-15 12:00")
	work(t, p)
	got := list(t, pool, "orders")
	if len(got) != 11 || got[10] != "2026-11-01 2026-12-01 open" {
		t.Errorf("after half a year: %v", got)
	}
	placed(t, pool, "2026-06-30 10:00")
}

// TestNewPartitionIsWhole: it has what the table has: indexes, foreign keys,
// checks, a generated column, an identity, and the index of open partitions.
func TestNewPartitionIsWhole(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-01-10 12:00")
	open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(monthly()))
	want(t, texts(t, pool, `select indexname::text from pg_indexes where tablename = 'orders_2026_01_01' order by 1`),
		"orders_2026_01_01_customer_id_placed_at_idx", "orders_2026_01_01_pkey", "orders_2026_01_01_waiting")
	ctx := t.Context()
	for _, bad := range []struct{ sql, code string }{
		{`insert into orders (id, customer_id, placed_at) values (dated_id('2026-01-10 10:00+00', 'orders_seq'), 9, '2026-01-10 10:00+00')`, "23503"},
		{`insert into orders (id, customer_id, placed_at, note) values (dated_id('2026-01-10 10:00+00', 'orders_seq'), 1, '2026-01-10 10:00+00', 'no')`, "23514"},
		{`insert into orders (id, customer_id, placed_at) values (dated_id('2026-01-10 10:00+00', 'orders_seq'), 1, '2026-02-10 10:00+00')`, "23514"}, // partition_follow
		{`insert into orders (id, customer_id, placed_at) values (dated_id('2027-01-10 10:00+00', 'orders_seq'), 1, '2027-01-10 10:00+00')`, "23514"}, // no partition
		{`insert into order_lines values (17, 1)`, "23503"},
	} {
		if _, err := pool.Exec(ctx, bad.sql); code(err) != bad.code {
			t.Errorf("%s: %v, want %s", bad.sql, err, bad.code)
		}
	}
	id := placed(t, pool, "2026-01-10 10:00")
	exec(t, pool, `insert into order_lines values ($1, 1)`, id)
	exec(t, pool, `update orders set note = 'gift wrapped' where id = $1`, id)
	want(t, texts(t, pool, `select words::text from orders`), "'gift':1 'wrapped':2")
	exec(t, pool, `insert into visits (day, page, seen_at) values ('2026-01-10', '/', '2026-01-10 10:00+00'), ('2026-02-10', '/', '2026-02-10 10:00+00')`)
	want(t, texts(t, pool, `select id::text from visits order by day`), "1", "2")
}

// TestSizeChanges: the next partition begins where the last one ends and goes to
// the next boundary of the new size.
func TestSizeChanges(t *testing.T) {
	pool, c, s := database(t, shop), &clock{}, &settings{size: partition.Month, ahead: 2}
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(s), visits.With(s))
	s.size = partition.Quarter
	c.set("2026-02-10 12:00")
	work(t, p)
	s.size = partition.Week
	c.set("2026-04-10 12:00")
	work(t, p)
	want(t, list(t, pool, "visits"), "2026-01-01 2026-02-01 open", "2026-02-01 2026-03-01 open", "2026-03-01 2026-04-01 open",
		"2026-04-01 2026-07-01 open", "2026-07-01 2026-07-06 open", "2026-07-06 2026-07-13 open")
	s.size = "decade"
	c.set("2026-07-10 12:00")
	if err := p.Work(t.Context()); err == nil || !strings.Contains(err.Error(), `"decade" is not a size`) {
		t.Errorf("a size that isn't one: %v", err)
	}
}

// TestKeyOfTime: a table split by a timestamptz.
func TestKeyOfTime(t *testing.T) {
	pool, c := database(t, `create table events (at timestamptz not null, what text) partition by range (at);`), &clock{}
	c.set("2026-01-10 12:00")
	events := partition.Declare(table.Of("events"))
	p := open(t, pool, quick(), partition.WithClock(c), events.With(monthly()))
	work(t, p)
	if got := list(t, pool, "events"); len(got) != 4 {
		t.Errorf("%v", got)
	}
	exec(t, pool, `insert into events values ('2026-01-31 23:59+00', 'a'), ('2026-02-01 00:00+00', 'b')`)
	want(t, texts(t, pool, `select tableoid::regclass::text from events order by at`), "events_2026_01_01", "events_2026_02_01")
}

// TestClosing: a partition closes when it is due, in the quiet hours alone: its
// indexes of open partitions go, and it takes a late change as before.
func TestClosing(t *testing.T) {
	pool, c, s := database(t, shop), &clock{}, monthly()
	c.set("2026-01-10 12:00")
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Fatal(err)
	}
	cfg := quick()
	cfg.zone = cairo // 02:00 there is 00:00 in UTC, in winter
	p := open(t, pool, cfg, partition.WithClock(c), orders.With(s), visits.With(&settings{size: partition.Month, ahead: 2}))
	id := placed(t, pool, "2026-01-10 10:00")

	c.set("2026-05-01 01:00") // 89 days after January's last day, and 4 in the night there
	work(t, p)
	c.set("2026-05-02 09:00") // due, by day
	work(t, p)
	if got := list(t, pool, "orders")[0]; got != "2026-01-01 2026-02-01 open" {
		t.Fatalf("closed too soon: %s", got)
	}
	c.set("2026-05-03 00:30") // summer time there: 03:30
	work(t, p)
	got := list(t, pool, "orders")
	if got[0] != "2026-01-01 2026-02-01 closed" || got[1] != "2026-02-01 2026-03-01 open" {
		t.Fatalf("%v", got)
	}
	if got := list(t, pool, "visits")[0]; got != "2026-01-01 2026-02-01 open" {
		t.Errorf("a table that never closes: %s", got)
	}
	want(t, texts(t, pool, `select indexname::text from pg_indexes where tablename = 'orders_2026_01_01' order by 1`),
		"orders_2026_01_01_customer_id_placed_at_idx", "orders_2026_01_01_pkey")
	want(t, texts(t, pool, `select to_char(closed_at at time zone 'UTC', 'YYYY-MM-DD HH24:MI') from partitions where state = 'closed'`), "2026-05-03 00:30")

	exec(t, pool, `update orders set state = 'returned' where id = $1`, id)
	placed(t, pool, "2026-01-20 10:00")
	want(t, texts(t, pool, `select state::text from orders order by id`), "returned", "waiting")

	c.set("2026-05-04 00:30")
	work(t, p) // it isn't closed twice
	want(t, texts(t, pool, `select to_char(closed_at at time zone 'UTC', 'YYYY-MM-DD HH24:MI') from partitions where state = 'closed'`), "2026-05-03 00:30")
	s.after = 0
	c.set("2026-12-03 00:30")
	work(t, p)
	want(t, texts(t, pool, `select count(*)::text from partitions where state = 'closed'`), "1")

	// The connection that did it is as it was.
	var conns []*pgxpool.Conn
	for range 8 {
		conn, err := pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, conn)
		var lock, statement string
		if err := conn.QueryRow(t.Context(), `select current_setting('lock_timeout'), current_setting('statement_timeout')`).Scan(&lock, &statement); err != nil || lock != "0" || statement != "0" {
			t.Errorf("lock_timeout %s, statement_timeout %s: %v", lock, statement, err)
		}
	}
	for _, conn := range conns {
		conn.Release()
	}
}

// tablespace makes one, dropped at cleanup with everything in it.
func tablespace(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	conn, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	b := make([]byte, 6)
	rand.Read(b)
	name := "cheap_" + hex.EncodeToString(b)
	exec(t, conn, `set allow_in_place_tablespaces = on`)
	exec(t, conn, fmt.Sprintf(`create tablespace %s location ''`, name))
	t.Cleanup(func() {
		pool.Exec(context.Background(), `drop schema public cascade`)
		if _, err := pool.Exec(context.Background(), `drop tablespace `+name); err != nil {
			t.Error(err)
		}
	})
	return name
}

// TestMoving: closed partitions go to close_to with their indexes, also those
// that were closed before it was set, and a tablespace that isn't there is an error.
func TestMoving(t *testing.T) {
	pool, c, s := database(t, shop), &clock{}, monthly()
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(s), visits.With(monthly()))
	placed(t, pool, "2026-01-10 10:00")
	c.set("2026-06-05 03:00")
	work(t, p)
	s.to = "nowhere"
	if err := p.Work(t.Context()); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("a tablespace that isn't there: %v", err)
	}

	s.to = tablespace(t, pool)
	work(t, p)
	want(t, texts(t, pool, `select c.relname::text from pg_class c join pg_tablespace s on s.oid = c.reltablespace where s.spcname = $1 and c.relname like 'orders%' order by 1`, s.to),
		"orders_2026_01_01", "orders_2026_01_01_customer_id_placed_at_idx", "orders_2026_01_01_pkey",
		"orders_2026_02_01", "orders_2026_02_01_customer_id_placed_at_idx", "orders_2026_02_01_pkey")
	want(t, texts(t, pool, `select name || ' ' || row_count || ' ' || tablespace from partition_view where state = 'closed' and parent = 'orders' order by 1`),
		"orders_2026_01_01 1 "+s.to, "orders_2026_02_01 0 "+s.to)
	// Nothing is left to move: a file that is copied is another one.
	const files = `select string_agg(relname || relfilenode, ' ' order by relname) from pg_class where relname like 'orders_2026_0%'`
	moved := texts(t, pool, files)
	work(t, p)
	want(t, texts(t, pool, files), moved...)

	// An index that a later migration adds goes where its partition is.
	exec(t, pool, `create index orders_when on orders (placed_at)`)
	work(t, p)
	want(t, texts(t, pool, `select count(*)::text from pg_indexes where tablename = 'orders_2026_01_01' and tablespace is distinct from $1`, s.to), "0")

	// The name that the view shows for the database's own tablespace is one too.
	s.to = "pg_default"
	work(t, p)
	want(t, texts(t, pool, `select distinct tablespace from partition_view`), "pg_default")
	back := texts(t, pool, files)
	work(t, p)
	want(t, texts(t, pool, files), back...)
}

// TestAReaderHoldsNobodyUp: while somebody reads the whole table, the next
// partition is made, and closing gives way until the reader is done.
func TestAReaderHoldsNobodyUp(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	ctx := t.Context()
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(monthly()))
	id := placed(t, pool, "2026-01-10 10:00")
	reader, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Rollback(context.Background())
	exec(t, reader, `select count(*) from orders`)

	c.set("2026-06-10 03:00")
	work(t, p)
	got := list(t, pool, "orders")
	if len(got) != 9 || got[8] != "2026-09-01 2026-10-01 open" || got[0] != "2026-01-01 2026-02-01 open" {
		t.Fatalf("with a reader: %v", got)
	}
	exec(t, pool, `update orders set state = 'paid' where id = $1`, id) // a writer isn't held up
	if err := reader.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	work(t, p)
	if got := list(t, pool, "orders")[0]; got != "2026-01-01 2026-02-01 closed" {
		t.Errorf("once the reader is done: %s", got)
	}
}

// TestAWriterOfAReferringTable: attaching a partition waits for whoever writes a
// table with a foreign key to it. It gives way, which is an error only when
// too few partitions are ready, and the writers go on.
func TestAWriterOfAReferringTable(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	ctx := t.Context()
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(monthly()))
	id := placed(t, pool, "2026-01-10 10:00")
	writer, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback(context.Background())
	exec(t, writer, `insert into order_lines values ($1, 1)`, id)

	c.set("2026-02-10 12:00") // two are still ready
	work(t, p)
	if n := len(list(t, pool, "orders")); n != 4 {
		t.Fatalf("%d partitions, want the 4 of before", n)
	}
	c.set("2026-03-10 12:00") // one is
	if err := p.Work(ctx); !errors.Is(err, partition.ErrNotReady) || code(err) != "55P03" || !strings.Contains(err.Error(), "table orders has 1 after today's") {
		t.Fatalf("with one ready: %v", err)
	}
	if n := len(list(t, pool, "visits")); n != 6 {
		t.Errorf("%d partitions of the other table, want 6", n)
	}
	exec(t, pool, `insert into order_lines values ($1, 2)`, id)
	// An app that starts then serves: today's is there.
	if _, err := partition.New(ctx, pool, quick(), partition.WithClock(c), partition.WithLogger(slog.New(slog.DiscardHandler)), orders.With(monthly()), visits.With(nil)); err != nil {
		t.Errorf("New with today's partition and one more: %v", err)
	}
	c.set("2026-06-10 12:00")
	if _, err := partition.New(ctx, pool, quick(), partition.WithClock(c), partition.WithLogger(slog.New(slog.DiscardHandler)), orders.With(monthly()), visits.With(nil)); !errors.Is(err, partition.ErrNotReady) {
		t.Errorf("New with no partition for today: %v", err)
	}
	if err := writer.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	work(t, p)
}

// payments is append-only and refers to two tables; a check of its own runs at commit
// and forgets to name its days.
const payments = `
create table tills (id bigint primary key, name text not null default '');
create table payers (id bigint primary key, name text not null default '');
insert into tills values (1); insert into payers values (1), (2);
create table payments (
    day date not null, id bigint generated always as identity,
    till_id bigint not null references tills, payer_id bigint not null references payers,
    primary key (day, id)
) partition by range (day);
create function refuse() returns trigger language plpgsql as $$ begin raise exception '% is append-only', tg_table_name; end $$;
create trigger no_change before update or delete on payments for each row execute function refuse();
create trigger no_truncate before truncate on payments for each statement execute function refuse();
create function look() returns trigger language plpgsql as $$ begin perform count(*) from payments where payer_id = new.payer_id; return null; end $$;
create constraint trigger look after insert on payments deferrable initially deferred for each row execute function look();
`

const pay = `insert into payments (day, till_id, payer_id) values ('2026-01-10', 1, 1)`

var paid = partition.Declare(table.Of("payments"))

// TestTableChanges: what a later migration takes from the table goes from the
// partitions that were made before it.
func TestTableChanges(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-01-10 12:00")
	open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(monthly()))
	const checks = `select count(*)::text from pg_constraint where conrelid = 'orders_2026_01_01'::regclass and conname = 'orders_note_check'`
	want(t, texts(t, pool, checks), "1")
	exec(t, pool, `alter table orders drop constraint orders_note_check`)
	want(t, texts(t, pool, checks), "0")
	exec(t, pool, `alter table orders drop column note cascade`)
	want(t, texts(t, pool, `select count(*)::text from pg_attribute where attrelid = 'orders_2026_01_01'::regclass and attname = 'note'`), "0")
}

// TestStatementTriggers: PostgreSQL gives a partition the table's row triggers and
// leaves out those of a whole statement, so a partition could be emptied behind the
// back of the table's guard.
func TestStatementTriggers(t *testing.T) {
	pool, c := database(t, payments+`
		create table payments_old (like payments including all excluding identity);
		alter table payments attach partition payments_old for values from (minvalue) to ('2026-01-01');
		create table audit (what text);
		create function noted() returns trigger language plpgsql as $$ begin insert into audit select tg_table_name || ' ' || count(*) from new_rows; return null; end $$;
		create trigger "Noted ON it" after insert on payments referencing new table as new_rows for each statement execute function noted();
		create trigger off before update of till_id on payments for each statement execute function refuse();
		alter table payments disable trigger off;`), &clock{}
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), paid.With(monthly()))
	const triggers = `select tgname || ' ' || tgenabled::text from pg_trigger where tgrelid = $1::text::regclass and not tgisinternal and tgtype & 1 = 0 order by 1`
	all := texts(t, pool, triggers, "payments")
	if len(all) != 3 {
		t.Fatalf("the table's own: %v", all)
	}
	want(t, texts(t, pool, triggers, "payments_2026_01_01"), all...)
	want(t, texts(t, pool, triggers, "payments_old"))
	c.set("2026-01-11 03:00") // one that others made gets them in the quiet hours
	work(t, p)
	work(t, p)
	want(t, texts(t, pool, triggers, "payments_old"), all...)
	for _, q := range []string{"truncate payments", "truncate payments_2026_01_01", "truncate payments_old"} {
		if _, err := pool.Exec(t.Context(), q); code(err) != "P0001" {
			t.Errorf("%s: %v", q, err)
		}
	}
	// What a later migration does to a trigger holds for the partitions there are.
	exec(t, pool, `create or replace trigger off before delete on payments for each statement execute function refuse();
		alter table payments enable always trigger off; alter table payments_old disable trigger no_truncate`)
	c.set("2026-01-11 04:00")
	work(t, p)
	for _, part := range []string{"payments_old", "payments_2026_01_01"} {
		want(t, texts(t, pool, triggers, part), "Noted ON it O", "no_truncate O", "off A")
		want(t, texts(t, pool, `select tgtype::text from pg_trigger where tgrelid = $1::text::regclass and tgname = 'off'`, part), "10") // before delete
	}
	const made = `select string_agg(oid::text || xmin::text, ' ' order by oid) from pg_trigger where tgrelid = 'payments_old'::regclass`
	before := texts(t, pool, made)
	work(t, p)
	want(t, texts(t, pool, made), before...) // and is done once

	// A statement on the table is one statement.
	exec(t, pool, pay)
	want(t, texts(t, pool, `select what from audit`), "payments 1")

	exec(t, pool, `select partition_trigger_drop('payments', 'no_truncate'), partition_trigger_drop('payments', 'off'), partition_trigger_drop('payments', 'no_change')`)
	exec(t, pool, `drop function refuse()`) // nothing holds it any more
	c.set("2026-01-12 03:00")
	work(t, p)
	exec(t, pool, "truncate payments_2026_01_01")
}

// TestAWriterOfAReferredTable: a partition gets its foreign keys with a lock on
// each table that they refer to. While one of those is busy, nobody who writes
// another waits, and nobody is ended by a deadlock, however long lock_wait is.
func TestAWriterOfAReferredTable(t *testing.T) {
	for _, wait := range []time.Duration{300 * time.Millisecond, 3 * time.Second} {
		t.Run(wait.String(), func(t *testing.T) {
			t.Parallel()
			pool, c, cfg := database(t, payments), &clock{}, quick()
			c.set("2026-01-10 12:00")
			cfg.wait = wait
			p := open(t, pool, cfg, partition.WithClock(c), paid.With(monthly()))
			others := hurried(t, pool, 700*time.Millisecond)
			tables := []string{"payers", "tills"}
			for i, busy := range tables {
				other := tables[1-i]
				c.set([]string{"2026-02-10 12:00", "2026-03-10 12:00"}[i])
				long, err := pool.Begin(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				exec(t, long, "update "+busy+" set name = 'x'")
				made := make(chan error, 1)
				go func() { made <- p.Work(t.Context()) }()
				time.Sleep(150 * time.Millisecond) // the maker waits for busy now
				exec(t, others, "update "+other+" set name = 'y' where id = 1")
				// Who holds the busy one goes on to the other.
				time.Sleep(min(wait, 1200*time.Millisecond)) // past deadlock_timeout
				exec(t, long, "update "+other+" set name = 'z' where id = 1")
				if err := long.Commit(t.Context()); err != nil {
					t.Error(err)
				}
				if err := <-made; err != nil {
					t.Error(err)
				}
				work(t, p)
				if n := len(list(t, pool, "payments")); n != 5+i {
					t.Errorf("%d partitions", n)
				}
			}
		})
	}
}

// hurried is a pool whose sessions fail when they wait for a lock for longer than
// most. The server counts, so a slow disk or a busy computer doesn't.
func hurried(t *testing.T, pool *pgxpool.Pool, most time.Duration) *pgxpool.Pool {
	t.Helper()
	cfg := pool.Config()
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = most.String()
	p, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// again runs each of the queries again and again until it is stopped, and none may
// fail.
func again(t *testing.T, pool *pgxpool.Pool, queries ...string) (stop func()) {
	done := make(chan struct{})
	var running sync.WaitGroup
	for _, q := range queries {
		running.Go(func() {
			for {
				if _, err := pool.Exec(t.Context(), q); err != nil {
					t.Errorf("%s: %v", q, err)
					return
				}
				select {
				case <-done:
					return
				case <-time.After(5 * time.Millisecond):
				}
			}
		})
	}
	return func() { close(done); running.Wait() }
}

// TestTheQueue: PostgreSQL lets nobody past who waits for a lock, so whoever comes
// after the maker waits as long as the maker does, though the lock is held by a
// writer who would let them by.
func TestTheQueue(t *testing.T) {
	cfg := quick()
	cfg.wait = 1500 * time.Millisecond
	const most = 700 * time.Millisecond // a tenth of a second, on a slow computer
	beside := func(t *testing.T, pool *pgxpool.Pool, p *partition.Partitions, long string, queries ...string) {
		t.Helper()
		tx, err := pool.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		exec(t, tx, long)
		stop := again(t, hurried(t, pool, most), queries...)
		time.AfterFunc(1800*time.Millisecond, func() { tx.Commit(context.Background()) })
		err = p.Work(t.Context())
		stop()
		if err != nil {
			t.Error(err)
		}
	}
	t.Run("making", func(t *testing.T) {
		t.Parallel()
		pool, c := database(t, payments), &clock{}
		c.set("2026-01-10 12:00")
		p := open(t, pool, cfg, partition.WithClock(c), paid.With(monthly()))
		c.set("2026-02-10 12:00")
		beside(t, pool, p, "update tills set name = 'long'", "insert into tills select max(id) + 1 from tills", "update payers set name = 'x' where id = 1")
		if n := len(list(t, pool, "payments")); n != 5 {
			t.Errorf("%d partitions: it isn't tried again in one call", n)
		}
	})
	old := `create table events (day date not null, at timestamptz, what text) partition by range (day);
		create function refuse() returns trigger language plpgsql as $$ begin raise 'no'; end $$;
		create trigger no_truncate before truncate on events for each statement execute function refuse();
		create table events_old partition of events for values from (minvalue) to ('2026-02-01');
		select partition_follow('events', 'at');
		insert into events values ('2026-01-01', '2026-01-01 10:00+00', 'a');`
	events := partition.Declare(table.Of("events"))
	t.Run("a check and a trigger", func(t *testing.T) {
		t.Parallel()
		pool, c := database(t, old), &clock{}
		c.set("2026-01-10 12:00")
		p := open(t, pool, cfg, partition.WithClock(c), events.With(monthly()))
		c.set("2026-01-10 03:00")
		beside(t, pool, p, "update events set what = 'b' where day = '2026-01-01'", "insert into events values ('2026-01-02', '2026-01-02 10:00+00', 'c')", "select from events")
		want(t, texts(t, pool, `select conname::text from pg_constraint where conrelid = 'events_old'::regclass and contype = 'c' and convalidated
			union all select tgname::text from pg_trigger where tgrelid = 'events_old'::regclass`), "partition_at", "no_truncate")
	})
	t.Run("moving", func(t *testing.T) {
		t.Parallel()
		pool, c := database(t, old), &clock{}
		space := tablespace(t, pool)
		s := monthly()
		c.set("2026-06-10 03:00")
		p := open(t, pool, cfg, partition.WithClock(c), events.With(s))
		work(t, p)
		s.to = space
		beside(t, pool, p, "update events set what = 'b' where day = '2026-01-01'", "select from events")
		want(t, texts(t, pool, `select tablespace from partition_view where name = 'events_old'`), space)
	})
}

// TestBusyTables: tables that somebody always writes still let a partition be
// made, when the app writes them in one order, whichever that is. When it doesn't,
// the maker may have to give way, and still ends nobody's transaction.
func TestBusyTables(t *testing.T) {
	for _, c := range []struct {
		name   string
		orders [][]string
	}{
		{"one order", [][]string{{"tills", "payers"}}},
		{"the other", [][]string{{"payers", "tills"}}},
		{"both", [][]string{{"tills", "payers"}, {"payers", "tills"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pool, clock, cfg := database(t, payments+"create sequence ids start 100;"), &clock{}, quick()
			clock.set("2026-01-10 12:00")
			cfg.wait = 300 * time.Millisecond
			// The maker looks for a deadlock much sooner than the writers, so it is the one
			// that PostgreSQL would end.
			hasty := pool.Config()
			hasty.ConnConfig.RuntimeParams["deadlock_timeout"] = "5ms"
			makers, err := pgxpool.NewWithConfig(t.Context(), hasty)
			if err != nil {
				t.Fatal(err)
			}
			defer makers.Close()
			p := open(t, makers, cfg, partition.WithClock(clock), paid.With(monthly()))
			var stop atomic.Bool
			var writers sync.WaitGroup
			for i := range 6 {
				tables := c.orders[i%len(c.orders)]
				writers.Go(func() {
					for !stop.Load() {
						err := pgx.BeginFunc(t.Context(), pool, func(tx pgx.Tx) error {
							// Never the same row, so any deadlock is the maker's.
							for _, tab := range tables {
								if _, err := tx.Exec(t.Context(), "insert into "+tab+" select nextval('ids')"); err != nil {
									return err
								}
								time.Sleep(3 * time.Millisecond)
							}
							return nil
						})
						if err != nil {
							t.Errorf("a writer: %v", err)
							return
						}
					}
				})
			}
			for _, day := range []string{"2026-02-10 12:00", "2026-03-10 12:00", "2026-04-10 12:00"} {
				clock.set(day)
				if err := p.Work(t.Context()); err != nil && (len(c.orders) == 1 || !errors.Is(err, partition.ErrNotReady)) {
					t.Error(err)
				}
			}
			stop.Store(true)
			writers.Wait()
			if n := len(list(t, pool, "payments")); n != 7 && len(c.orders) == 1 {
				t.Errorf("%d partitions", n)
			}
		})
	}
}

// TestLocksOfAttach: attach takes no lock that the maker didn't have before, on
// any kind of foreign key, or it would wait for it while it holds the others.
func TestLocksOfAttach(t *testing.T) {
	pool, c := database(t, `
		create table regions (id bigint primary key) partition by range (id);
		create table regions_a partition of regions for values from (0) to (10);
		create table regions_b partition of regions for values from (10) to (20);
		create table people (id bigint primary key);
		create table notes (id bigint primary key, region bigint references regions, person bigint references people, answers bigint references notes) partition by range (id);
		create table marks (note bigint references notes, k int) partition by range (k);
		create table marks_a partition of marks for values from (0) to (10);
		create table links (note bigint references notes);
		create table seen (at_end boolean, tab regclass, mode text);
		create function look() returns event_trigger language plpgsql as $$ begin
			insert into seen select tg_event = 'ddl_command_end', relation, mode from pg_locks join pg_class c on c.oid = relation
			where pid = pg_backend_pid() and relkind in ('r', 'p') and relnamespace = 'public'::regnamespace
				and mode not in ('AccessShareLock', 'RowShareLock', 'RowExclusiveLock');
		end $$;
		create event trigger look_before on ddl_command_start when tag in ('ALTER TABLE') execute function look();
		create event trigger look_after on ddl_command_end when tag in ('ALTER TABLE') execute function look();`), &clock{}
	c.set("2026-01-10 12:00")
	open(t, pool, quick(), partition.WithClock(c), partition.Declare(table.Of("notes")).With(monthly()))
	want(t, texts(t, pool, `select distinct tab::text from seen where at_end and tab::text !~ '^notes_' order by 1`),
		"links", "marks", "notes", "people", "regions", "regions_a", "regions_b")
	// The first partition saw none before it, and the last is nobody else's yet. Who
	// has a share row exclusive lock needn't wait for the weaker one, and a share lock
	// is a new partition's, from its indexes.
	want(t, texts(t, pool, `select distinct tab || ' ' || mode from seen a where at_end and tab <> 'notes_2026_04_01'::regclass and mode <> 'ShareLock'
		and not exists (select 1 from seen b where not b.at_end and b.tab = a.tab and b.mode in (a.mode, 'ShareRowExclusiveLock'))`))
}

// scanned is a partition in a line of explain, not an index of it.
var scanned = regexp.MustCompile(` on (notes_before|notes_\d{4}_\d\d_\d\d)( |$)`)

// TestAdopting: a table that was split late has its old rows in one large
// partition, which the module takes as its own, with the check it lacks.
func TestAdopting(t *testing.T) {
	const old = `
		create table notes (id bigint primary key generated always as identity, at timestamptz not null);
		insert into notes (at) select timestamptz '2025-01-01 00:00+00' + n * interval '1 day' from generate_series(0, 300) n;
		alter table notes rename to notes_before;
		alter index notes_pkey rename to notes_before_pkey;
		alter table notes_before alter id drop identity;
		create table notes (like notes_before including defaults) partition by range (id);
		alter table notes add primary key (id);
		do $$ begin execute format('alter table notes attach partition notes_before for values from (minvalue) to (%s)', dated_id_floor('2026-01-10')); end $$;
		select partition_follow('notes', 'at');
		select partition_while_open('notes', 'at', '(at)');`
	pool, c := database(t, old), &clock{}
	notes := partition.Declare(table.Of("notes"))
	c.set("2026-01-09 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), notes.With(monthly()))
	got := texts(t, pool, `select concat_ws(' ', name, from_day, until_day) from partition_view order by until_day`)
	want(t, got, "notes_before 10/01/2026", "notes_2026_01_10 10/01/2026 01/02/2026", "notes_2026_02_01 01/02/2026 01/03/2026", "notes_2026_03_01 01/03/2026 01/04/2026")
	// How many partitions a query of the column that follows reads.
	reads := func() int {
		read := map[string]bool{}
		for _, line := range texts(t, pool, `explain select from notes where at >= '2026-02-05 00:00+00'`) {
			if m := scanned.FindStringSubmatch(line); m != nil {
				read[m[1]] = true
			}
		}
		return len(read)
	}
	if n := reads(); n != 3 {
		t.Errorf("before its check is there, %d partitions are read, want 3", n)
	}
	if err := p.MakeSince(t.Context(), notes, at("2020-01-01 00:00")); err != nil {
		t.Error(err) // the old one reaches back to the beginning
	}
	c.set("2026-01-09 03:00")
	work(t, p)
	if n := reads(); n != 2 {
		t.Errorf("with its check, %d partitions are read, want 2", n)
	}
	c.set("2026-04-20 03:00")
	work(t, p)
	want(t, texts(t, pool, `select name from partitions where state = 'closed'`), "notes_before")
	want(t, texts(t, pool, `select indexname::text from pg_indexes where tablename = 'notes_before'`), "notes_before_pkey")

	// A partition that somebody took away is forgotten.
	exec(t, pool, `alter table notes detach partition notes_before`)
	work(t, p)
	want(t, texts(t, pool, `select name from partitions where name = 'notes_before'`))

	// One that was given another name, or was put in another's place, is the same days.
	exec(t, pool, `alter table notes attach partition notes_before for values from (minvalue) to (`+texts(t, pool, `select dated_id_floor('2026-01-10')::text`)[0]+`)`)
	work(t, p)
	exec(t, pool, `alter table notes_before rename to notes_old`)
	work(t, p)
	want(t, texts(t, pool, `select name from partitions where until_day = '2026-01-10'`), "notes_old")
	open(t, pool, quick(), partition.WithClock(c), notes.With(monthly()))

	// Rows whose dates differ stop the check, and are said.
	pool = database(t, strings.Replace(old, "2025-01-01", "2026-01-01", 1))
	c.set("2026-01-09 03:00")
	p = open(t, pool, quick(), partition.WithClock(c), notes.With(monthly()))
	if err := p.Work(t.Context()); code(err) != "23514" || !strings.Contains(err.Error(), "notes_before") {
		t.Errorf("rows of other days: %v", err)
	}
}

// TestSchemaErrors: what the module can't work with is said when the app
// starts.
func TestSchemaErrors(t *testing.T) {
	long := strings.Repeat("a", 50)
	for _, c := range []struct{ name, sql, table, want string }{
		{"missing", ``, "orders", "table orders isn't there"},
		{"plain", `create table orders (id bigint)`, "orders", "isn't partitioned"},
		{"a view", `create view orders as select 1`, "orders", "isn't partitioned"},
		{"a list", `create table orders (id bigint) partition by list (id)`, "orders", "isn't partitioned by range"},
		{"two columns", `create table orders (id bigint, d date) partition by range (d, id)`, "orders", "is split by 2 columns"},
		{"an expression", `create table orders (id bigint) partition by range ((id + 1))`, "orders", "is split by an expression"},
		{"another type", `create table orders (id int) partition by range (id)`, "orders", "is split by id, a integer"},
		{"no time zone", `create table orders (at timestamp) partition by range (at)`, "orders", "a timestamp without time zone"},
		{"a default partition", `create table orders (id bigint) partition by range (id); create table rest partition of orders default`, "orders", "has a default partition"},
		{"no end", `create table orders (d date) partition by range (d); create table rest partition of orders for values from ('2026-01-01') to (maxvalue)`, "orders", "no partition can follow one without an end"},
		{"an id within a day", `create table orders (id bigint) partition by range (id); create table part partition of orders for values from (minvalue) to (1000)`, "orders", "1000 isn't the first id of a day"},
		{"not midnight", `create table orders (at timestamptz) partition by range (at); create table part partition of orders for values from ('2026-01-01 00:00+02') to ('2026-02-01 00:00+02')`, "orders", "isn't midnight in UTC"},
		{"follow of nothing", `create table orders (d date) partition by range (d); select partition_follow('orders', 'placed_at')`, "orders", `partition_follow for "placed_at"`},
		{"follow of a number", `create table orders (d date, n int) partition by range (d); select partition_follow('orders', 'n')`, "orders", `partition_follow for "n"`},
		{"a long name", `create table ` + long + `aaa (d date) partition by range (d)`, long + "aaa", "names longer than"},
		{"a long column", `create table orders (d date, ` + long + `aaaa date) partition by range (d); select partition_follow('orders', '` + long + `aaaa')`, "orders", "whose check would have a name longer than"},
		{"a long index", `create table ` + long + ` (d date) partition by range (d); select partition_while_open('` + long + `', 'waiting', '(d)')`, long, "gives the index waiting"},
		{"not given to New", `create table orders (d date) partition by range (d); create table visits (d date) partition by range (d); select partition_follow('visits', 'd')`, "orders", "table visits is declared by a migration"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pool := database(t, c.sql)
			_, err := partition.New(t.Context(), pool, nil, partition.Declare(table.Of(c.table)).With(nil))
			if !errors.Is(err, partition.ErrSchema) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
	t.Run("no Schema", func(t *testing.T) {
		pool := database(t, partition.SchemaDown+`create table orders (d date) partition by range (d)`)
		if _, err := partition.New(t.Context(), pool, nil, orders.With(nil)); !errors.Is(err, partition.ErrSchema) || !strings.Contains(err.Error(), "copy partition.Schema") {
			t.Errorf("%v", err)
		}
	})
	t.Run("twice", func(t *testing.T) {
		pool := database(t, shop)
		if _, err := partition.New(t.Context(), pool, nil, orders.With(nil), visits.With(nil), orders.With(nil)); err == nil || !strings.Contains(err.Error(), "orders twice") {
			t.Errorf("%v", err)
		}
	})
	defer func() {
		if recover() == nil {
			t.Error("Declare of no table doesn't panic")
		}
	}()
	partition.Declare(table.Name{})
}

// TestSchemaDown: it leaves nothing of Schema.
func TestSchemaDown(t *testing.T) {
	pool := database(t, ``)
	exec(t, pool, partition.SchemaDown)
	want(t, texts(t, pool, `select relname::text from pg_class where relnamespace = 'public'::regnamespace
		union all select proname::text from pg_proc where pronamespace = 'public'::regnamespace
		union all select typname::text from pg_type where typnamespace = 'public'::regnamespace`))
	exec(t, pool, partition.Schema)
}

// TestMakeSince makes the partitions of old rows, and refuses a day that must be
// a mistake.
func TestMakeSince(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(&settings{size: partition.Quarter, ahead: 2}))
	for range 2 {
		if err := p.MakeSince(t.Context(), orders, at("2025-10-15 08:00")); err != nil {
			t.Fatal(err)
		}
	}
	if got := list(t, pool, "orders"); len(got) != 7 || got[0] != "2025-10-01 2025-11-01 open" || got[2] != "2025-12-01 2026-01-01 open" {
		t.Errorf("%v", got)
	}
	placed(t, pool, "2025-10-15 08:00")
	if err := p.MakeSince(t.Context(), orders, at("1026-10-15 08:00")); err == nil || !strings.Contains(err.Error(), "more than 600") {
		t.Errorf("a thousand years: %v", err)
	}
	if err := p.MakeSince(t.Context(), orders, at("1999-12-01 08:00")); err == nil || !strings.Contains(err.Error(), "only days from 2000") {
		t.Errorf("before the first id: %v", err)
	}
	if err := p.MakeSince(t.Context(), partition.Declare(table.Of("events")), at("2025-10-15 08:00")); err == nil {
		t.Error("a table that New doesn't have")
	}
}

// TestMakeSinceFillsGaps: partitions that others made may leave days out.
func TestMakeSinceFillsGaps(t *testing.T) {
	t.Run("a day's partition isn't a month", func(t *testing.T) {
		pool, c := database(t, `create table events (day date not null) partition by range (day);
			create table events_a partition of events for values from ('2026-01-02') to ('2026-02-01');`), &clock{}
		c.set("2026-01-10 12:00")
		events := partition.Declare(table.Of("events"))
		p := open(t, pool, quick(), partition.WithClock(c), events.With(monthly()))
		if err := p.MakeSince(t.Context(), events, at("2023-01-01 00:00")); err != nil { // 1,097 days
			t.Error(err)
		}
		// Somebody took one away, and Work hasn't seen it yet.
		exec(t, pool, `alter table events detach partition events_2025_12_01; drop table events_2025_12_01`)
		if err := p.MakeSince(t.Context(), events, at("2023-01-01 00:00")); err != nil {
			t.Error(err)
		}
		if n := len(list(t, pool, "events")); n != 41 {
			t.Errorf("%d partitions", n)
		}
	})

	pool, c := database(t, `create table events (day date not null) partition by range (day);
		create table events_a partition of events for values from ('2025-09-01') to ('2025-10-01');
		create table events_b partition of events for values from ('2025-11-10') to ('2025-12-01');
		create table events_c partition of events for values from ('2026-01-01') to ('2026-02-01');`), &clock{}
	c.set("2026-01-10 12:00")
	events := partition.Declare(table.Of("events"))
	p := open(t, pool, quick(), partition.WithClock(c), events.With(&settings{size: partition.Month, ahead: 2}))
	since := func(day string) {
		t.Helper()
		if err := p.MakeSince(t.Context(), events, at(day)); err != nil {
			t.Fatal(err)
		}
	}
	since("2025-12-05 00:00")
	if got := list(t, pool, "events"); len(got) != 6 || got[2] != "2025-12-01 2026-01-01 open" {
		t.Errorf("one gap: %v", got)
	}
	since("2025-08-20 00:00")
	want(t, list(t, pool, "events")[:6], "2025-08-01 2025-09-01 open", "2025-09-01 2025-10-01 open", "2025-10-01 2025-11-01 open",
		"2025-11-01 2025-11-10 open", "2025-11-10 2025-12-01 open", "2025-12-01 2026-01-01 open")
}

// TestManyAtOnce: servers that start together make each partition once.
func TestManyAtOnce(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-06-10 03:00")
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			p, err := partition.New(t.Context(), pool, quick(), partition.WithClock(c), partition.WithLogger(slog.New(slog.DiscardHandler)), orders.With(monthly()), visits.With(monthly()))
			if err != nil {
				t.Error(err)
				return
			}
			if err := p.Work(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := len(list(t, pool, "orders")); n != 4 {
		t.Errorf("%d partitions", n)
	}
}

// TestWarnings: PostgreSQL's table of locks, which every connection shares, may
// be too small for the pool.
func TestWarnings(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-01-10 12:00")
	said := func(pool *pgxpool.Pool) string {
		var b strings.Builder
		_, err := partition.New(t.Context(), pool, nil, partition.WithClock(c), orders.With(nil), visits.With(nil),
			partition.WithLogger(slog.New(slog.NewTextHandler(&b, &slog.HandlerOptions{Level: slog.LevelWarn}))))
		if err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	if got := said(pool); got != "" {
		t.Errorf("with 8 connections: %s", got)
	}
	cfg := pool.Config()
	cfg.MaxConns = 10000
	large, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer large.Close()
	if got := said(large); !strings.Contains(got, "raise max_locks_per_transaction") {
		t.Errorf("with 10,000: %q", got)
	}
}

// TestPoolOfOne: the module never holds one connection while it asks for
// another.
func TestPoolOfOne(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	cfg := pool.Config()
	cfg.MaxConns = 1
	one, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	c.set("2026-01-10 03:00")
	p, err := partition.New(ctx, one, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(monthly()))
	if err != nil {
		t.Fatal(err)
	}
	c.set("2026-06-10 03:00")
	if err := p.Work(ctx); err != nil {
		t.Fatal(err)
	}
	if got := list(t, pool, "orders")[0]; got != "2026-01-01 2026-02-01 closed" {
		t.Error(got)
	}
}

// TestQuietHours: a text that isn't quiet hours is refused, and Work says so.
func TestQuietHours(t *testing.T) {
	for _, bad := range []string{"", "02:00", "2-5", "02:00-25:00", "02:00 - 05:00"} {
		if partition.ValidQuietHours(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	pool, c, cfg := database(t, shop), &clock{}, quick()
	c.set("2026-01-10 12:00")
	p := open(t, pool, cfg, partition.WithClock(c), orders.With(monthly()), visits.With(monthly()))
	closed := func(quiet, now string) bool {
		t.Helper()
		exec(t, pool, `update partitions set state = 'open'`)
		cfg.quiet = quiet
		c.set(now)
		work(t, p)
		return slices.ContainsFunc(list(t, pool, "orders"), func(s string) bool { return strings.HasSuffix(s, "closed") })
	}
	for _, q := range []struct {
		quiet, now string
		want       bool
	}{
		{"22:00-04:00", "2026-06-10 23:00", true}, {"22:00-04:00", "2026-06-11 03:59", true}, {"22:00-04:00", "2026-06-11 04:00", false},
		{"02:00-05:00", "2026-06-11 02:00", true}, {"02:00-05:00", "2026-06-11 05:00", false}, {"00:00-00:00", "2026-06-11 12:00", true},
	} {
		if got := closed(q.quiet, q.now); got != q.want {
			t.Errorf("%s at %s: closed %v", q.quiet, q.now, got)
		}
	}
	cfg.quiet = "at night"
	if err := p.Work(t.Context()); err == nil || !strings.Contains(err.Error(), `"at night" is not quiet hours`) {
		t.Errorf("%v", err)
	}
}

// TestDeclarationsChange: an index of open partitions that a later migration
// adds or takes back, on the partitions there are.
func TestDeclarationsChange(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	c.set("2026-01-10 12:00")
	p := open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(nil))
	c.set("2026-05-10 03:00")
	work(t, p) // January is closed
	exec(t, pool, `select partition_while_open('orders', 'state', '(state)'); select partition_index_drop('orders', 'waiting')`)
	has := func(part string) []string {
		return texts(t, pool, `select indexname::text from pg_indexes where tablename = $1 and indexname !~ 'pkey|idx' order by 1`, part)
	}
	want(t, has("orders_2026_01_01"))
	want(t, has("orders_2026_05_01"), "orders_2026_05_01_state")
	if _, err := pool.Exec(t.Context(), `select partition_while_open('orders', 'state', '(state, id)')`); code(err) != "23505" {
		t.Errorf("an index declared twice: %v", err)
	}
	exec(t, pool, `drop table order_lines, orders; select partition_forget('orders')`)
	want(t, texts(t, pool, `select parent from partitions where parent = 'orders' union all select parent from partition_indexes union all select parent from partition_dates where parent = 'orders'`))
}

// TestCheck and TestAtMost: the helpers for apps' tests.
func TestCheck(t *testing.T) { partitiontest.Check(t, database(t, shop), orders, visits) }

type failures struct {
	testing.TB
	msgs []string
}

func (f *failures) Helper() {}
func (f *failures) Errorf(format string, a ...any) {
	f.msgs = append(f.msgs, fmt.Sprintf(format, a...))
}

func TestAtMost(t *testing.T) {
	pool, c := database(t, shop), &clock{}
	ctx := t.Context()
	c.set("2026-01-10 12:00")
	open(t, pool, quick(), partition.WithClock(c), orders.With(monthly()), visits.With(&settings{size: partition.Month, ahead: 2}))
	id := placed(t, pool, "2026-01-10 10:00")
	for _, c := range []struct {
		name, sql string
		args      []any
		most      int
		want      string // "" when it passes
	}{
		{"by id", `select from orders where id = $1`, []any{id}, 1, ""},
		{"a line and its order", `insert into order_lines values ($1, 1)`, []any{id}, 1, ""},
		{"placing one", place, []any{at("2026-01-10 11:00")}, 1, ""},
		{"by the days of its id", `select from orders where id >= dated_id_floor($1) and id < dated_id_floor($2)`, []any{at("2026-01-10 00:00"), at("2026-01-11 00:00")}, 1, ""},
		{"two months", `select from orders where id >= dated_id_floor($1) and id < dated_id_floor($2)`, []any{at("2026-01-20 00:00"), at("2026-02-11 00:00")}, 1, "2 partitions of orders were locked"},
		{"by the column that follows", `select from orders where placed_at >= $1 and placed_at < $2`, []any{at("2026-01-10 00:00"), at("2026-01-11 00:00")}, 1, "4 partitions of orders were locked"},
		{"every month", `select from orders where customer_id = $1`, []any{1}, 2, "4 partitions of orders were locked, and 2 at most were expected: orders_2026_01_01, orders_2026_02_01"},
		{"too few to tell", `select from visits where day = $1`, []any{at("2026-01-10 00:00")}, 2, "has only 3 partitions; it needs more than 3"},
		{"no split table", `select from customers`, nil, 1, "touched no partitioned table"},
		{"a mistake", `select from nowhere`, nil, 1, "nowhere"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for range 7 { // on one connection or another, PostgreSQL would keep a plan by now
				f := &failures{TB: t}
				partitiontest.AtMost(f, pool, c.most, func(tx pgx.Tx) error {
					_, err := tx.Exec(ctx, c.sql, c.args...)
					return err
				})
				if got := strings.Join(f.msgs, "\n"); (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
					t.Fatalf("got %q, want %q", got, c.want)
				}
			}
		})
	}
	want(t, texts(t, pool, `select count(*)::text from order_lines`), "0") // rolled back
}

// TestAtMostAtCommit: what a check reads at commit counts too.
func TestAtMostAtCommit(t *testing.T) {
	pool, c := database(t, payments), &clock{}
	c.set("2026-01-10 12:00")
	open(t, pool, quick(), partition.WithClock(c), paid.With(monthly()))
	insert := func(tx pgx.Tx) error { _, err := tx.Exec(t.Context(), pay); return err }
	f := &failures{TB: t}
	partitiontest.AtMost(f, pool, 1, insert)
	if len(f.msgs) != 1 || !strings.Contains(f.msgs[0], "4 partitions of payments were locked") {
		t.Errorf("a check at commit that reads every partition: %q", f.msgs)
	}
	exec(t, pool, `create or replace function look() returns trigger language plpgsql as $$ begin raise 'unbalanced'; end $$`)
	f = &failures{TB: t}
	partitiontest.AtMost(f, pool, 1, insert)
	if len(f.msgs) != 1 || !strings.Contains(f.msgs[0], "at commit") || !strings.Contains(f.msgs[0], "unbalanced") {
		t.Errorf("a transaction that couldn't be committed: %q", f.msgs)
	}
}
