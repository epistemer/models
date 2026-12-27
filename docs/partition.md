# partition: big tables by month, and old months out of the way (design)

> Status: **locked by epistemer on 2026-12-26** ("Yes, lock it"), choice by choice (§11).
> The module is `github.com/epistemer/models/partition`. The first half, making and
> closing partitions, is built first; what waits for the second half is marked *later*.

epistemer asked on 2026-12-26 for "efficient partitioning and archiving
strategies", then how far the dates can be admin settings, and which package
should do it. The figures here were measured for this record on PostgreSQL 16.16;
§9 says how, and what is only worked out from them.

## 1. What it is for, and what it isn't

**It isn't for speed until a table is very large.** One plain table took 13,400
orders a second with 100 million rows in it, on 4 cores. An app that takes ten a second
has no use for partitions there. On a wide table they even cost speed (§3).

It is for what follows when a table never stops growing:

- **Disk and backups.** Old months can lose the indexes nobody uses any more, move
  to a cheaper disk, or leave the database, one month at a time. A plain table
  can only be deleted from row by row.
- **Upkeep.** Vacuum, a rebuilt index or a changed one works on a month and not on
  everything.
- **Reports by date** read the months they name.

| The table | Partition it? |
|---|---|
| Small, or its rows are let go after a while | no: one table and `delete` |
| Append-only, large, read by date | yes, by its date |
| Found by id, changed for a while after | only once its size troubles the backup or the disk (about 100 GB, a rule of thumb): by an id that carries its day (§2) |
| Holds keys that must stay unique for ever, and little else | no: it is the keys table (§3) |

Waiting costs little, which is the other thing measured: a plain table whose rows
are found by a bigint id became the first partition of a partitioned one in a
single transaction of a quarter of a second, foreign key and 18 indexes included (§8).

## 2. An id that carries its day

PostgreSQL keeps a key unique in a partitioned table only if the key holds the
column that the table is split by. Split by `placed_at`, the primary key becomes
`(id, placed_at)`, every table that refers to an order carries both, and a lookup
by id alone opens every month.

So the table is split by the id, and the id says which day it is of:

```
 16 bits             37 bits
+------------------+------------------------+
| days since 2000  | a sequence's next value |   dated_id(at, seq)
+------------------+------------------------+
```

- It is a `bigint`, as before. Types, foreign keys and `where id = $1` stay as they
  are, and that query opens one partition.
- It is below 2^53, so it survives a JavaScript number, until the year 2179. The
  sequence has 137 billion values, and may start again after that, since the day differs.
- Ids still grow with time, day by day, and with the sequence within a day.
- The day is the UTC day of the time the row is recorded, given by the app's
  clock. A range of dates is a range of ids: `id >= dated_id_floor($since)`.

A table that nothing refers to, such as a log or a day's figures, needs none of
this: it is split by its own `date` or `timestamptz` column. The module reads which
of the two it is from the column's type.

**Dates beside the id.** `partition_follow('orders', 'placed_at')` says that a column
always falls on the id's day. Each partition then gets a `check` on it, which
refuses a row whose two dates differ, and lets PostgreSQL leave the other months unread for
a query that names only `placed_at`. It still locks them all to find that out, so a
query that runs often names the key: `id >= dated_id_floor($since)`.

## 3. Keys that are unique for ever

A key that the server makes can carry its day too, so it is unique within its
month and the month is known from the key. A key that **others** make, such as the
idempotency key of a customer's request, says nothing of its month: sent again
in March, January's must still be found.

The usual answer is a small table, not partitioned, with the key and the row's id.
Measured, inserts a second with 8 connections, and the log written for each:

| Rows | One plain table | Months + a keys table | Months, the key unique within its month |
|---|---|---|---|
| 1 million | 32,200 · 0.6 KB | 32,300 · 0.7 KB | 32,600 · 0.6 KB |
| 10 million | 31,300 · 1.1 KB | 29,500 · 1.3 KB | 31,700 · 1.1 KB |
| 100 million | 13,400 · 4.9 KB | 12,400 · 4.8 KB | 33,600 · 0.5 KB |
| disk at 100 million | 13 + 12 GB indexes | 21 + 12 GB | 13 + 12 GB |

**The key that must be unique for ever is the whole cost, wherever it is kept.** It
is random, so each insert touches another page of an index that no longer fits in
memory. A keys table moves that index; it doesn't remove it, and it writes
one more row. It was no faster than the plain table at any size.

**A wide table loses.** The second trial had about twenty indexes on the orders, nine lines to
each, and four changes of an order after it is placed, with 5 million of them. One plain table of orders
took 1,610 a second; months with a keys table took 1,150, though they wrote less log (16 KB each against
26). Each statement now looks through the partitions and locks more, and that outweighed the smaller
indexes.

What follows:

1. **Don't add a keys table for speed.** It is the price of being able to let old
   months go, and is paid when a table is split (§8), not before.
2. **Only for keys that others make.** One is enough for most tables. Keys the
   server makes are dated.
3. **A key that grows costs nothing.** An index on `(document, step)` or on a dated
   id is written at its end, which is always in memory. Such a table needs no
   partitions for its writes however large it is.
4. The rows that come together, a key and its order, are written in one
   transaction. Two requests with one key meet at the keys table's primary key, as
   they did at the plain table's: no new waiting.

The module has no API for this: a keys table is four lines of the app's SQL, and the
guide shows them.

## 4. What an app writes

**The migration is the declaration.** SQL already says how a table is split, sqlc
reads it, and it runs in every test, so a mistake in it stops the build. The module
ships its own small tables and functions as `const Schema`, as `counter` does.

```sql
create sequence orders_seq;
create table orders (
    id          bigint primary key,
    customer_id bigint not null,
    placed_at   timestamptz not null,
    state       order_state not null
) partition by range (id);
create index orders_customer on orders (customer_id, placed_at desc);        -- in every month, for good

select partition_follow('orders', 'placed_at');
select partition_while_open('orders', 'waiting', '(state, placed_at)');      -- only until a month is closed
```

```sql
-- name: OrderInsert :one
insert into orders (id, customer_id, placed_at, state)
values (dated_id(@placed_at, 'orders_seq'), @customer_id, @placed_at, @state) returning id;
```

**Go names the table and gives it its settings:**

```go
var Orders = partition.Declare(models.OrderTable)

parts, err := partition.New(ctx, pool, cfg, Orders.With(ordersPartitions{cfg}))
if err != nil {
	return err // ErrSchema: the database isn't as declared, and what differs
}
j.HandleKind(PartitionWork, func(ctx context.Context, _ jobs.Run) error { return parts.Work(ctx) }) // every hour
```

- `models.OrderTable` is generated, by a new small generator, `tables`: one typed name
  for each table. A table that is renamed breaks the build.
- Partitions themselves are never written in a migration: there is always a next
  month. `Work` makes them, and `New` makes what is missing before the app serves.
- A table that a migration calls `partition_follow` or `partition_while_open` for, and that
  isn't given to `New`, is `ErrSchema`: nobody would make its partitions.

### 4.1 The Go API

Built, as [interface.md §4.12](interface.md#412-package-partition-a15) has it:

```go
package partition // import "github.com/epistemer/models/partition"

const Schema, SchemaDown = `...`, `...`

func Declare(t table.Name) *Table
func (t *Table) Name() table.Name
func (t *Table) With(s Settings) Set // nil: the defaults

func New(ctx context.Context, pool *pgxpool.Pool, cfg Config, opts ...Option) (*Partitions, error)
func (p *Partitions) Work(ctx context.Context) error                                      // all that is due; safe to repeat
func (p *Partitions) MakeSince(ctx context.Context, t *Table, day time.Time) error        // before old rows are loaded
func WithClock(c Clock) Option
func WithLogger(l *slog.Logger) Option

type Settings interface { // one table's (§6)
	Size() Size // Week, Month, Quarter
	Ahead() int
	CloseAfterDays() int
	CloseTo() string
}
type Config interface { // what the tables share
	PartitionsQuietHours() string
	PartitionsQuietZone() *time.Location
	PartitionsLockWait() time.Duration
}

var ErrSchema, ErrNotReady error
```

The list for a page is a view, `partition_view`, which models turns into a listing: the
table, the days, the state, the rows, the size and the tablespace.

**Added while it was built,** each for a need that the design had missed: `MakeSince`, for a load of old rows,
which find no partition otherwise; `WithClock`, for tests that live on another day; `quiet_zone`, since 02:00 is
somewhere; and in SQL `partition_index_drop`, `partition_trigger_drop` and `partition_forget`, for later and down
migrations.

### 4.2 Tests, `partitiontest`

- `Check(t, pool, tables...)` takes the tables through their life on the test's own database, which was
  just migrated: partitions are made, one is closed, and the next ones are opened, months later.
- `AtMost(t, pool, 2, func(tx pgx.Tx) error {...})` fails when the transaction locked
  more than two partitions. **A query that forgets to name its month is right in every
  test and slow only after a year.** This is the test that finds it on the first day. It fails too when the table has too few
  partitions to tell. What waits for the commit, such as a deferred trigger, runs at the end and counts too.

### 4.3 Later: leaving and coming back

None of this is in the released API until it does something. `Declare` then takes a second value, so the
upgrade doesn't compile until each table says when a month may leave:

```go
var Orders = partition.Declare(models.OrderTable, partition.Rules{MayLeave: settled})

// settled names what keeps a month in the database. Nothing: it may leave.
func settled(ctx context.Context, tx pgx.Tx, s partition.Span) ([]partition.Hold, error) {
	from, until := s.IDs()
	n, err := models.New(tx).OrdersStillReturnable(ctx, from, until)
	if err != nil || n == 0 {
		return nil, err
	}
	return []partition.Hold{{Why: l10nReturnable, Rows: n}}, nil
}
```

```go
type Rules struct {
	MayLeave func(ctx context.Context, tx pgx.Tx, s Span) ([]Hold, error) // no default: Never and Anytime say it on purpose
}
type Span struct{ From, Until time.Time } // UTC midnights
func (s Span) IDs() (from, until int64)
type Hold struct {
	Why  i18n.TKer
	Rows int64
}

type Store interface { // two small functions over the app's file storage, an Option of New
	Put(ctx context.Context, name string, r io.Reader) (key string, err error)
	Open(ctx context.Context, key string) (io.ReadCloser, error)
}

func (p *Partitions) Leave(ctx context.Context, part Name) error                 // now, by hand: ErrHeld with its holds
func (p *Partitions) BringBack(ctx context.Context, part Name) error             // to look at a month, or change it
func (p *Partitions) Verify(ctx context.Context, part Name) error                // reads the file again
func (p *Partitions) InUse(ctx context.Context, keys []string) ([]string, error) // for the file store
func (t *Table) Holding(ctx context.Context, tx pgx.Tx, id int64) (Part, error)  // the part an id is of, gone or not
```

`partitiontest.RoundTrip(t, pool, Orders)` exports a month of the test's own rows, lets it leave
and brings it back, and compares. The settings `leave_after_days`, `back_for_days` and `drop_after_days`, and the
states *gone* and *back*, come with it.

## 5. The life of a month

| State | What it is | Rows can be written |
|---|---|---|
| **open** | made ahead; every index | yes |
| **closed** | frozen by a last vacuum; the while-open indexes dropped; perhaps on another disk | yes: a return in an old month works as before |
| **gone** (*later*) | proved in a file, then out of the database | no: the row isn't there, and `Holding` says where it is |
| **back** (*later*) | loaded again from its file | yes; it leaves again after `back_for_days` |

**A closed month still takes a late change.** The first idea was to make it read
only. Nothing in closing needs that, and forbidding it would hold months open for one
order in a million that is returned late. It is read only just while it is
exported.

**Opening.** PostgreSQL's own `create table ... partition of` waits for every reader of
the table, and every writer waits behind it. Made apart and then attached, it took
3 ms behind the same reader. Three rules come with it:

- No default partition: with one, attaching waits as before, since the default must
  be locked and searched. A row for which there is no month is an error, so months are
  made well ahead, at every start and by the job, and `Work` fails loudly (`ErrNotReady`) while fewer than two
  are ready.
- Attaching locks every table that a foreign key of this one points at, and every one whose foreign key points here,
  against their writers. PostgreSQL takes those locks one after the other: whoever writes the first table then waits for
  whoever writes the last, and with tables that are written all the time some of those writers were ended by a
  deadlock. So the module takes them all itself before it attaches, within a tenth of a second or not at all. When one
  is refused it gives all of them back and begins again with that one.
- **Whoever waits for a lock holds up everybody behind it,** since PostgreSQL lets nobody past: beside one transaction
  that stayed open, all other writers stood still for as long as the module waited. So no step waits longer than a tenth
  of a second for a lock that others would queue behind. It pauses for `lock_wait` (one second) and tries again, five
  times in all, and then leaves the rest to the next hour.
- PostgreSQL gives a partition the table's triggers for each row, and leaves out those that run once a statement. So
  `truncate` of one partition would get past a trigger that forbids it for the table. The module gives each
  partition these too.
- One maker at a time, under an advisory lock.

**Closing** runs one month at a time: `drop index concurrently`, `vacuum (freeze)`, and the
move where there is a place to move to. For a month of 9 million rows the
vacuum took 4 s.
An index that is on the parent can't be dropped from one month, which is why the
while-open ones are declared apart and made on each month by the module.

**The move locks the month** while its files are copied: PostgreSQL has no other way that
keeps foreign keys. 2.4 GB took 3.5 s on the same fast disk, and will take minutes on a cheap one. **It can hold up the whole table
meanwhile, today's rows too:** a plan that a connection has cached locks every month before it leaves any out (§7),
also for a row found by its id. Only a query planned for its own values passes, if it names another month by the
column the table is split by. So the move waits for the quiet hours, and `close_to` is empty until an admin sets it: set
it only where the table can stand still that long.

**Leaving** (*later*). Every step can be cut off and is gone on with by the next run. A month isn't left read only by one that was
cut off: the next run, at any hour, goes on or takes the triggers of step 2 away.

1. Ask `MayLeave`, and whether rows elsewhere still refer to this month: PostgreSQL
   refuses to detach it then. A table that refers to another leaves first.
2. Close it to writers, with triggers on this month alone, for its rows and for `truncate`. Taking a right away
   isn't enough: writes through the parent don't look at it. **Then ask `MayLeave` again,** since a late change may have
   come in before the triggers.
3. Copy it out in the order of its key, in parts of at most 1 GiB, each with its SHA-256,
   and a manifest: the table and its oid, the span, the rows, and each column's number, name and type. Columns that PostgreSQL
   works out itself are left out.
4. **Prove it.** Open the files from the store, load them into a table beside it, and
   compare every row both ways, as text and with `except all`: plain `except` takes three equal rows for one, and has no
   answer for `json`. A sum of the file alone proves that it was kept, not that it can be read back.
5. Look whether the month is still the one that was copied. A migration fires no trigger, so its columns are compared,
   and the number of its file on disk (`pg_relation_filenode`), which every rewrite and `truncate` changes. If it isn't, go back
   to 3. Then `detach partition concurrently`, and look once more before the month counts as gone. Cut off, it stays
   "pending", and the next run finishes it.
6. Keep the detached table for seven days. Then read the files from the store again, and only if they are whole drop it.

**What detaching holds up.** Nobody, if no foreign key points at the table. If one does, PostgreSQL reads the whole table
that refers to it, and holds up its writers meanwhile: 0.6 s for 4 million rows, with or without an index, on
versions 14 to 18. It is one more reason to let such a table stay, and step 5 waits for the quiet hours.

**Coming back** (*later*) is 4 and an attach. While the month is back, a trigger notes the first change of its rows.
Without one, and with the columns that its file has, it leaves again with that file; otherwise it gets a new file, and
the old one is kept.

**One way to write a value.** `copy` writes a date, an interval, a `bytea` or a float by the session's own settings, so one file could mean
two things: `01/02/2026`. Copying out, proving and loading all set them the same (ISO dates, UTC, hex, every digit,
UTF-8), and the manifest says how.

**The format** is PostgreSQL's own `copy` text, gzipped. 9 million rows went out in 11 s, and
were loaded again and compared in 21 s. It is
readable without PostgreSQL and in any later version, and Go's standard library
is all it takes. Rejected: `copy` binary (it follows the version's own types),
Parquet (a library, and types that don't match), `pg_dump` (a program of the right
version beside the app).

### 5.1 What a month that has left costs

This is why `leave_after_days` starts at never:

- **Queries don't know.** A list, a total or a search just doesn't find the rows.
  `Holding` tells a page "in the archive since May" for one id; a total over
  all time must come from figures kept elsewhere.
- **Migrations don't reach it.** The manifest has each column's number in PostgreSQL, which a new name doesn't change
  and no other column is given. So a column that was renamed comes back under its new name, one that was dropped is left
  out, and one that was added takes its default, or null. What can't be told stops the month from coming back, with
  `ErrShape`: a type that changed, a new column that must have a value and has no fixed default, or a column
  that isn't found by its name in a table that was made anew, whose numbers begin again. The list shows at every start which
  months that is true of.
- **What a migration fills in, it doesn't fill in there.** A new column that it filled for the old rows is empty in a month
  that was away.
- **The rest may have moved on.** A row that it refers to may be gone, a check may be stricter, an enum may lack a value.
  The attach fails then, the error says on what, and the month stays in its file.
- **Its files are the only copy** once the backups from before it left are gone. They need a
  backup of their own, and nothing deletes them.

### 5.2 Backups

A base backup plus the log (WAL) goes back to any moment as before, since what a month is
and where its file is are rows in the same database:

- Back to before it left: its rows are there, and the file is one nobody needs.
- Back to after: the database says "gone", and the file must exist, so the files are restored with the
  uploads. Their own backup has the days of step 6 for it: until then the rows are in the database, and in its backups.
- A closed month is still in every base backup. Only leaving makes the backup smaller, or an
  incremental one (PostgreSQL 17 and later), which skips what didn't change.

## 6. The settings

A cfgx group for each table, from a nested module `partitionschema`, which names them once:
`partitionschema.Table("orders")`.

| Key | Starts at | |
|---|---|---|
| `partitions.orders.size` | `month` | or `week`, `quarter`. For partitions made from now on |
| `partitions.orders.ahead` | 3 | how many are ready before their time (2 to 24) |
| `partitions.orders.close_after_days` | 90 | after its last day; 0 is never |
| `partitions.orders.close_to` | empty | the tablespace that closed ones move to; empty: they stay |
| `partitions.orders.leave_after_days` | 0: **never** | *later*; not less than closing |
| `partitions.orders.back_for_days` | 30 | *later*; how long one that was brought back stays |
| `partitions.quiet_hours` | `02:00-05:00` | when closing, moving and leaving may run |
| `partitions.quiet_zone` | `UTC` | the time zone of those hours |
| `partitions.lock_wait` | `1s` | how long a step that finds a table busy pauses before it tries again |
| `partitions.drop_after_days` | 7 | *later*; how long a detached table is kept |

How often the work runs is the app's job schedule (every hour, or it could miss the quiet ones), and where the files go is its file
storage's setting.

**What stays in code,** since no admin could choose it safely: which tables are split and by
what; which indexes are for open months; `MayLeave`; that a month leaves only once its
file was read back; that there is no default partition; and UTC.

**Changing the size** touches no partition that exists. The next one starts where the last
one ends and runs to the next boundary of the new size, so one in between may be short. A
query doesn't care: it names dates.

**UTC, and not the app's own day.** A partition's bounds can never move, and a time zone's
rules, or the setting that names it, can. A business day in another zone then opens two partitions
twelve times a year.

**A row that arrives late.** The table is split by the time a row is *recorded*, which is
always now. When the thing happened is another column. So only a load of old data writes
into an old month, and that works while the month is there.

## 7. Locks, and how many partitions

A plan that PostgreSQL has cached locks **every** partition before it leaves any out, in every version up to 19
([its documentation](https://www.postgresql.org/docs/current/ddl-partitioning.html): "still locked at the
beginning of execution"). It tries such a plan on the sixth run of a query in each connection. The table of locks
is shared, and once it is full every transaction fails. Measured with one connection, and two indexes on each partition:

| Partitions | A row by its id | A customer's newest 20, no date named | A new connection's first query | Locks: at most, and usually |
|---|---|---|---|---|
| 12 (a year of months) | 0.08 ms | 0.2 ms | 2 ms | 39, 6 |
| 120 (ten years) | 0.08 ms | 1.9 ms | 9 ms | 363, 6 |
| 520 (ten years of weeks) | 0.09 ms | 14 ms | 39 ms | 1,563, 6 |

- **Months, not days.** Ten years of days would be 3,650. The module offers no day, and weeks only for a table that
  is let go early.
- **`max_locks_per_transaction = 1024`** (it starts at 64) goes in the app's deployment notes, and `New` logs a
  warning when all partitions and their indexes, times the pool's connections, wouldn't fit. The room is shared: that many for each connection that PostgreSQL allows, and one
  may take more than its part.
- **Not `force_custom_plan` for everything.** It takes away that sixth run, but in the wide trial of §3 it cost 22% of the
  speed. It belongs on a function or trigger that runs for each row and names its month.
- A query that must look at every month (a search by a reference) works, and gets slower by two or three hundredths
  of a millisecond a month.

## 8. Splitting a table that is already large

Partitions are said to be hard to add later. For a table found by a bigint id they
aren't, because every dated id is above every id a sequence has given so far: the old
table becomes the first partition, from the beginning to today.

1. While the app runs: make the keys table, have the app write it too, and fill it from the
   old rows (3 s for a million).
2. Add the check that all old ids are below today's, `not valid`, then validate it (0.25 s).
3. **One transaction, 0.26 s:** drop the foreign keys that point here, rename the table, make the partitioned
   one with the same indexes, and with the old one's defaults, foreign keys, triggers, grants and owned sequence, which all stay
   behind otherwise. Attach the old table (its own indexes are taken over, none is built), attach one for the rest of this
   month, from today to the 1st, make the views again, and add the foreign keys back `not valid`. Where the table that refers here is split itself, PostgreSQL takes
   `not valid` only from 18 on; before that, the key is checked at once, and its writers wait.
4. While the app runs: validate the foreign keys (0.2 s).

Tried on a table with a million wide rows and 23 indexes, 18 of them taken over; and before on 3 million narrow ones,
0.09 s. Nothing in step 3 reads the rows, so more of them shouldn't make it longer. **The views** follow the table
that was renamed, so each one that reads it is made again in step 3 with `create or replace view` and its own
definition, read before the renaming (`pg_get_viewdef`). In a third trial, 26 views, 7 foreign keys that point here and
18 indexes went over in one transaction of 0.1 s, with a million rows, and the views gave the same rows after it.

The old rows stay in one large partition that can close, and leaves only as a whole. That is the one thing lost by
waiting.

## 9. How it was measured

PostgreSQL 16.16 on 4 cores, 2 GB of shared buffers and about 4 GB left for the system's
cache, on a local NVMe disk; `synchronous_commit` on, `jit` off, 8 connections, from the same machine.
Orders of about 130 bytes with a random 36-character key, 30,000 customers, 10 million
a month, over ten months. Each figure is one run of 25 to 90 seconds after a checkpoint. In the third
column at 100 million the last month had just begun, which is its best day; at a month's end it is
the figure of the line above. The wide trial's writes ran as functions inside the database, in three
transactions for each order. The life of a month (§5) was gone through once with a script on PostgreSQL: a late change in a closed
month, leaving, a column added meanwhile, and coming back. sqlc v1.29.0 reads the SQL and types
the insert.

**Not measured, and worked out:** a disk over a network, where
each page read costs about a millisecond (0.6 reads for an insert into the plain
table at 100 million rows, so about that much longer each); several billion rows; PostgreSQL 17 to 19, whose
documentation says the same of the locks. The exported rows were made up and much alike, so their size as a file says nothing.

## 10. What was rejected

| | Why not |
|---|---|
| **pg_partman** | An extension that the database's host must offer, set up by rows of text in its own table. It makes and drops partitions well; it has no closing, and it detaches or drops without a proof |
| **TimescaleDB** | An extension with its own licence and its own limits on foreign keys |
| **Splitting by `placed_at`** where others refer to the row | Two columns in every foreign key, and an id alone opens every month |
| **UUIDv7 as the key** | The same idea in 16 bytes, in each index and each foreign key, and PostgreSQL makes them only from 18 on. It can be added beside dated ids later |
| **Declaring it all in Go, with the migration generated** | models never writes a migration ([ADR 0009](adr/0009-migrations-and-seeds.md), D2), and SQL would be declared twice |
| **A keys table made by the module** | It would hide the one real cost (§3) |
| **Making closed months read only** | §5 |
| **Partitions by day** | §7 |
| **Another database for old months**, read through a foreign table | A second server to run and back up, for rows that are hardly read |

## 11. Decided by epistemer (2026-12-26)

1. **The home:** `models/partition`, a nested module with `partitionschema` and `partitiontest`. The tables' names
   come from "A generator of its own" (`tables`, with the package `table`, in the root), and not from `views`, which was
   the other way offered.
2. **The migration is the declaration** (§4), and Go holds only what SQL can't say and the settings. "Yes, next one"
3. **Dated ids** (§2) for tables that others refer to. "Yes, next one"
4. **A closed month still takes a late change** (§5). "Yes, next one"
5. **The order of building:** first opening, closing and `AtMost`; leaving and coming back later. "Yes, last one"

And the whole: "Yes, lock it".

**Additions, decided on 2026-12-27** ("Lock them"), for what building the first half showed:

1. **`MakeSince`** makes the partitions for rows older than the start, so that an existing table can move onto the module.
2. **`quiet_zone`,** a setting: the time zone of the quiet hours.
3. **Taking a declaration back,** in SQL, for later and down migrations: `partition_index_drop`,
   `partition_trigger_drop` and `partition_forget`.
4. **`Declare` takes the table alone.** Its second argument, `Rules`, comes with leaving, which alone needs it.
5. **`lock_wait` is the pause between two tries** for a lock, and not how long one is waited for, so that nobody is held up
   for long while a partition is made.

**Other packages** need no new public call. jobs runs `Work`, on a runner of its own, since one
that proves a month would hold up the others. files' `Put` and `Open` are enough, later, with
`InUse` asked beside the app's own. cfgx's short getters for a group fit
`Settings`; until they are released an app writes four one-line methods for each table.
