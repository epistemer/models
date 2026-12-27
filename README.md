# models

neozp's generators for database models that [sqlc](https://sqlc.dev)
generates. sqlc writes the Go models; models adds a translatable label for
every enum value, table, view and column; `Label()`, `Value()`, text
methods and an option list for every enum type; a paged, searchable
listing method and a column set for every view whose name ends in `_view`;
a column set for every report, a `:many` query whose name ends in `Report`;
`RegisterTypes` for pgx; and a typed name for every table. It is five trivial generators run by
[genx](https://github.com/epistemer/genx), plus four small runtime
packages, `listing`, `option`, `column` and `table`, whose types neozp's table
and form packages and `partition` build on; [i18n](https://github.com/epistemer/i18n) turns the
labels into Go.

```go
status.Label().T(ctx)                              // "Paid", or its translation
models.L10nOrder_Status.T(ctx)                     // a column's label
models.L10n("table.shop_order.status").T(ctx)      // the same, by SQL name
models.AllOrderStatusOptions()                     // []option.SelectOption, for a select input
option.Static(id, event.Name)                      // an option whose label is data
status.UnmarshalText([]byte("bogus"))             // an error: not a value of OrderStatus
cfg.AfterConnect = models.RegisterTypes            // pgxpool: enums and enum arrays

// import "github.com/epistemer/models/listing"
// import "github.com/epistemer/models/column"
o := models.ShopOrderListViewColumns
paid := column.Where(q.ListShopOrderListView, o.Status.Is(models.OrderStatusPaid)) // a view, narrowed
rows, total, err := paid(ctx, listing.Query{       // a page of it
	Search: "ann", SearchIn: []string{o.Email.Name},
	Sort:   []listing.Sort{{Column: o.PlacedAt.Name, Desc: true}, {Column: o.ID.Name}},
	Limit:  20,
})

rows, err := q.OrdersReport(ctx, params)           // a report: your own :many query
c := models.OrdersReportColumns                    // its columns: name, label, kind, getter
c.Paid.Label.T(ctx)                                // "Paid", or its translation
c.Paid.Get(rows[0])                                // column.Value{Int: 1}
```

## Quickstart: an app on sqlc

You need genx v0.2.0 or later, i18n v0.2.0 or later and sqlc v1.29.0.
[examples/shop](examples/shop/README.md) is the result.

**1. Add the tools and the libraries.** In the app's module root:

```bash
go get -tool github.com/sqlc-dev/sqlc/cmd/sqlc@v1.29.0
go get -tool github.com/epistemer/genx/cmd/genx@latest
go get github.com/epistemer/models@latest github.com/epistemer/i18n@latest
```

**2. Have sqlc write its request.** Next to `gen: go:` in `sqlc.yaml`, a
`gen: json:` block writing into the same directory:

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "db/schema.sql"
    queries: "db/query.sql"
    gen:
      go:
        package: "models"
        out: "models"
        sql_package: "pgx/v5"
        emit_all_enum_values: true
        emit_pointers_for_null_types: true # optional: *T for nullable columns
        overrides:                         # optional: your types; column sets read them
          - db_type: "pg_catalog.numeric"
            go_type: {import: "github.com/shopspring/decimal", type: "Decimal"}
          - db_type: "pg_catalog.numeric"
            go_type: {import: "github.com/shopspring/decimal", type: "Decimal", pointer: true}
            nullable: true
          - db_type: "timestamptz"   # date, pg_catalog.timestamp likewise
            go_type: {import: "time", type: "Time"}
          - db_type: "timestamptz"
            go_type: {import: "time", type: "Time", pointer: true}
            nullable: true
      json:
        out: "models"
        filename: "codegen_request.json"
```

**3. Write the manifest**, `genx.yaml`, at the module root:

```yaml
version: 1
producers:
  - name: sqlc
    run:   [go, tool, sqlc, generate, -f, sqlc.yaml]
    check: [go, tool, sqlc, diff, -f, sqlc.yaml]
    emits:
      - path: models/codegen_request.json
        domain: sqlc.request/v1
use:
  - github.com/epistemer/models:
      generators: [labels, enums, views, pgx]
      params:
        table_prefix: shop_   # if your tables carry one; else use [labels, enums, views, pgx]
  - github.com/epistemer/i18n: [labels]
```

`views` and `pgx` need sqlc's `sql_package: "pgx/v5"` (`pgx` needs v5.7.0
or later); leave `views` out of the list if the app has no view whose name
ends in `_view` and no report, and both if it uses another driver.

**sqlc's Go options.** Column sets read whatever Go type sqlc gives a
field: pgtype's with its defaults, `*T` with
`emit_pointers_for_null_types: true`, or an override's type such as
`decimal.Decimal`, `time.Time`, `uuid.UUID` or an app's `type ID int64`.
A type they can't read panics when the models package is initialized, so
any test that imports it catches it. With pointers on, sqlc still types
`date`, `timestamp`, `timestamptz` and `uuid` with pgtype unless you
override them, and it matches `db_type` spelled `timestamptz`,
`pg_catalog.timestamp`, `date`, `uuid`, `pg_catalog.numeric` and
`pg_catalog.interval` (it ignores `pg_catalog.timestamptz` and `timestamp`
without a word). `decimal.Decimal`'s text drops trailing zeros (`12.5` for
`12.50`). `interval` takes no kind and is left out of a set.

**Enums.** Each enum type gets `MarshalText` and `UnmarshalText`, which
refuse a value the enum doesn't have, so handlers answers a bad path
parameter with a 400. `RegisterTypes(ctx, conn)` registers every enum and
its array with pgx, which can't encode `[]OrderStatus` without it: set it
as your pool's `AfterConnect`.

**Listings.** A `listing.Query` names columns by their SQL names; an
unknown one, a search with no `SearchIn`, a nil filter value or a negative
limit returns an error wrapping `listing.ErrQuery` (a bad request) before
any SQL runs. A value its column can't take, like `"bogus"` for an enum,
fails in pgx or PostgreSQL instead, so convert values by column type first.
A non-nil value that encodes as NULL (`pgtype.Text{}`) matches nothing. For
stable pages, end `Sort` on a column unique in the view, such as `id`.
To embed the listing methods in your own interface next to sqlc's
`Querier`, set sqlc's `emit_interface: true`:
`type Q interface { models.Querier; models.Listings }`.

**Arrays.** A view can hold what other tables have of a row as an array of
text, integers or an enum. `listing.Has` keeps the rows whose array holds a
value: `{Column: c.Statuses.Name, Op: listing.Has, Value: models.OrderStatusPaid}`
for the customers with a paid order. Cast an aggregate, or sqlc can't tell
its type: `ARRAY(SELECT o.status FROM …)::order_status[] AS statuses`.

**Reports.** A `:many` query whose name ends in `Report` gets
`<Query>Columns`, the column set a view gets, with labels for its title and
columns. You run the query yourself. It needs two columns or more, each with a
name of its own (`AS`), and no `sqlc.embed`; the run stops and says so
otherwise. Cast what the query computes, `sum(fee)::numeric` or
`max(placed_at)::timestamptz`: without a `database:` in its config, sqlc
types a `sum` as `bigint` and gives `max` no type, which leaves the column
out. With `numeric` overridden to `decimal.Decimal`, also
`coalesce(sum(fee), 0)::numeric`, since sqlc takes a cast for NOT NULL.

**Interfaces for tables and forms.** models owns what a table or form
package needs from the models, so those packages depend on models and not
the other way: `option.SelectOption` (`Value()`, `Label()`), which every
enum value implements; `listing.Source` (`ListingQuery()`), which a
listing method takes and which `listing.Query` implements itself, so a
table can pass its own state; and `listing.Labeler` (`LabelOf`), which an
app implements to show the text of the id a link column is filtered by
(rows carry their own text through the view's joins).

`table_prefix` is removed from table and column names in variables,
English text and column keys, so set it before translations exist. sqlc
keeps the prefix in its own Go names (`AppOrderView`, so
`ListAppOrderView`), and models doesn't follow sqlc's `rename`: with a
prefix, one relation has two names in Go. Tables without a prefix avoid
that (interface §3). If
sqlc's `out` isn't `models`, set `dir` (and `package`, if the directory's
name isn't the package's).

**4. Keep the generators required.** A file in any package, with that
package's name:

```go
//go:build genx

package main

import (
	_ "github.com/epistemer/i18n"
	_ "github.com/epistemer/models"
)
```

**5. Generate.** If your code already imports the models package and sqlc
hasn't written it yet, `go mod tidy` fails until it has; `-e` gets past it:

```bash
go mod tidy -e
go tool genx
go mod tidy
```

genx runs sqlc, then models' `labels`, `enums`, `views` and `pgx`, then
i18n's `labels`, and writes `models/zz_models.labels.json`,
`models/zz_models_enums.go`, `models/zz_models_views.go` (when a view's name
ends in `_view`, or a `:many` query's in `Report`), `models/zz_models_pgx.go` and `models/zz_models_i18n.go`. Commit them with `codegen_request.json` and
`genx.lock`. To regenerate from `go generate`, put
`//go:generate go tool genx` in a file of any package genx doesn't write
into, and not in the `//go:build genx` file, which `go generate` skips.

**6. Check in CI.** `go tool genx check` fails when anything is stale, the
request included (through `sqlc diff`). From a test, with
`github.com/epistemer/genx/genxtest`:

```go
func TestGenerated(t *testing.T) { genxtest.AssertGenerated(t) }
```

People then translate the labels in the running app; see i18n.

## Migrations and seeds

The nested module `github.com/epistemer/models/migrate` runs an app's
golang-migrate files and its seeds, and `migrate/migratetest` tests them
(interface §4.8, §4.9):

```bash
go get github.com/epistemer/models/migrate@latest
```

- **Files.** Keep the migrations as `db/migrations/NNNNNN_name.up.sql` and
  `.down.sql`, and point sqlc's `schema:` at that directory. sqlc skips the
  down files.
- **Startup.** Call `migrate.New(ctx, pool, migrations)`, then `Up(ctx)`. It
  stops on a database that never ran an older file;
  `Up(ctx, migrate.AskSkipped(os.Stdin, os.Stdout))` asks whether to run it now.
- **History.** `Runs(ctx)` lists every run, the newest first.
- **Seeds.** `Seed(ctx, seeds...)` runs each `migrate.Seed{Name, Run}`
  once per database, in its own transaction. `Run` gets a `pgx.Tx`, which
  the app's sqlc queries take, or which `Run` wraps in the app's own
  transaction type to call its business functions. `Ended`, when set,
  learns whether that transaction committed, so the app's after-commit
  hooks run there.
- **What isn't a seed.** Plain reference data belongs in an up-migration;
  data that must pass the app's rules may be a seed. Users, groups and
  permissions belong to auth and access, which models doesn't import, so
  the app seeds them itself.
- **Failures.** A file is atomic, and a failed one leaves the database
  dirty until `Force`. A new enum value can't be used in the file that adds
  it.
- **Tests.**
  - `migratetest.Pool(t, url, migrations)` gives each test a database of
    its own, with every migration applied. The role needs CREATEDB.
  - `migratetest.RoundTrip` proves that every down migration undoes its up.
  - `migratetest.Fixtures` loads SQL rows.

[examples/shop](examples/shop/README.md) migrates, seeds and lists.

## Counters per period

The nested module `github.com/epistemer/models/counter` keeps a count and a
sum for each subject, name and period (a day or a calendar month in the
app's zone), changed in the app's transaction (interface §4.10):

```go
cal := counter.In(cairo)
day, _ := cal.Period(counter.Day, now)
key := counter.Key{Subject: counter.Subject{Type: "customer", ID: "42"}, Name: "orders", Period: day}

v, err := counter.Lock(ctx, tx, key) // check a limit safely
if v[0].Count+1 > limit { /* refuse */ }
err = counter.Add(ctx, tx, key, 1, amount)
```

Copy `counter.Schema` into a migration of the app's own.

## Large tables, split by date

The nested module `github.com/epistemer/models/partition` keeps a large table in
partitions of a week, a month or a quarter: it makes them ahead of time, and closes old ones by
settings that admins change (interface §4.12). The migration declares it:

```sql
create table orders (id bigint primary key, placed_at timestamptz not null, ...) partition by range (id);
select partition_follow('orders', 'placed_at');
select partition_while_open('orders', 'waiting', '(state, placed_at)'); -- an index that old partitions don't keep
```

```go
var Orders = partition.Declare(models.OrderTable) // from the generator `tables`

parts, err := partition.New(ctx, pool, cfg, Orders.With(ordersPartitions{cfg})) // makes what is missing
err = parts.Work(ctx)                                                           // from a job, every hour
```

- **It isn't for speed** until a table is very large: [partition.md](docs/partition.md) has
  the measurements, and what size is worth it. Splitting a table later is a transaction of a fraction of a second.
- **An id carries its day** (`dated_id`), so keys, foreign keys and `where id = $1` stay as they are.
- **Test the queries:** `partitiontest.AtMost(t, pool, 1, ...)` fails on one that would search every partition.

Copy `partition.Schema` into a migration of the app's own.
[examples/shop](examples/shop/README.md) keeps its visits that way.

## What you get

| SQL | Key | Variable | Path |
|-----|-----|----------|------|
| enum `order_status`, value `paid` | `enum.order_status.paid` | `L10nOrderStatusPaid` | `enum.order_status.paid` |
| table `shop_order` | `table.shop_order` | `L10nOrder` | `table.shop_order` |
| its column `customer_id` | `table.shop_order.Order_CustomerId` | `L10nOrder_CustomerId` | `table.shop_order.customer_id` |
| view `shop_order_list_view` | `table.shop_order_list_view` | `L10nOrderListView`; method `ListShopOrderListView` | `table.shop_order_list_view` |
| query `OrdersReport`, `:many` | `table.orders_report` | `L10nOrdersReport`; set `OrdersReportColumns` | `table.orders_report` |

The English text is the SQL comment, else the name made readable; an enum
value's is the value made readable (`in_review` → "In Review"). Keys are
permanent, and changing `table_prefix` changes column keys. Names that
would give a key two meanings, or a variable that can't compile, stop the
run with a message. [docs/interface.md](docs/interface.md) has every rule,
refusal and limit.

## Documentation

| Document | Answers |
|----------|---------|
| [docs/interface.md](docs/interface.md) | The contract: what an app writes and gets back (locked) |
| [docs/adr/](docs/adr/) | Why: the design (0001), the labels spike (0002), the test module (0003), models on a large schema (0004), listings of views (0005), UI interfaces (0006), column sets (0007, 0008), reports (0011) |
| [docs/roadmap.md](docs/roadmap.md) | The plan, with a done-when for each item |
| [docs/status.md](docs/status.md) | The log of working sessions |
| [CHANGELOG.md](CHANGELOG.md) | Releases |

Part of neozp, alongside [cfgx](https://github.com/epistemer/cfgx),
[i18n](https://github.com/epistemer/i18n) and
[genx](https://github.com/epistemer/genx). License: [MIT](LICENSE).
