---
name: models
description: How to use models (github.com/epistemer/models), neozp's generators for database models that sqlc generates. Use it when adding labels, enum Label()/Value()/MarshalText()/UnmarshalText() methods and option lists (option.SelectOption, option.Static) or view listings (List<Type> with a listing.Source or listing.Query: search, filters, sort, paging, total, listing.Has for a filter on a view's array column, and column.Where with c.State.Is(v), Not, From, To, Before or Has for a filter that the program writes) to an app's sqlc models, building a table or form package on models' interfaces (option.SelectOption, listing.Source, listing.Labeler), writing the sqlc.yaml gen json block (with emit_pointers_for_null_types and overrides such as decimal.Decimal or time.Time, which column sets read through column.Field) or the genx.yaml entries for models (labels, enums, views, pgx with RegisterTypes for pgxpool's AfterConnect, the dir, package and table_prefix parameters), running database migrations and seeds (the nested module models/migrate: migrate.New, Up with AskSkipped or RunSkipped, To, Force, Status, Runs for the history of every run, Seed with Run and Ended for the app's after-commit hooks, ErrDirty, ErrAhead, ErrSkipped, ErrNotCurrent; migratetest.Pool, RoundTrip, Fixtures; golang-migrate files as sqlc's schema), keeping a count and a sum per subject, name and day or month in the app's transaction (the nested module models/counter: counter.Schema, Get, Add, Lock for a limit check, Key, Subject, Value, Span Day/Month, Period, ParsePeriod, In and Calendar, ErrKey, ErrSpan, ErrPeriod), splitting a large table by date (the nested module models/partition: partition.Schema, Declare, New, Work, MakeSince, Settings, dated_id, partition_follow, partition_while_open, partition_view, ErrSchema, ErrNotReady; partitiontest.Check and AtMost; partitionschema.Group and Table), the generator tables with models.OrderTable and package table, declaring listing column names, seed names and counter names once as typed Go values instead of repeated strings, writing a report as a :many query whose name ends in Report, which gets a column set <Query>Columns, reading what models generates (keys table.<table>.<T>_<C>, enum.<enum>.<value>, L10n variables, L10n(path), <Type>Columns), or fixing one of its refusals.
---

# Using models

Written for **models v0.10.1** (2026-12-27, A15: the generator `tables` and
the package `table`), **`migrate/v0.9.0`** (2026-12-27, A13: a record of every
run), **`counter/v0.1.0`** (2026-12-14), and **`partition/v0.1.0`** with
**`partition/partitionschema/v0.1.0`** (2026-12-27, A15), on genx `v0.2.0`,
i18n `v0.2.0`, sqlc `v1.29.0` and, for `views` and `pgx`, pgx v5.7.0 or later.
Look at the versions in the app's go.mod; if one is newer, read the repo's
CHANGELOG.md (a nested module is tagged with its directory in front, as
`migrate/vX.Y.Z`). The contract is
[docs/interface.md](https://github.com/epistemer/models/blob/main/docs/interface.md)
(locked 2026-11-14, amendments A1–A15); when this skill and that file
disagree, the file wins. The why is ADR 0001, ADR 0005 for views, ADR 0006
for the UI interfaces, ADR 0007 for column sets, ADR 0008 for reading any
field type, ADR 0009 for migrations and seeds, ADR 0010 for counters and
ADR 0011 for reports. What is marked A10, A11 or A12 needs v0.8.0,
A14 v0.9.0, and the generator `tables` v0.10.0. A
complete app is `examples/shop`. The source is
https://github.com/epistemer/models. Load the `i18n` skill too (models'
labels are i18n keys), and the `genx` skill for the manifest.

Release tags this skill is written for: `v0.7.0`, `v0.8.0`, `v0.9.0`, `v0.10.0`, `v0.10.1`, `counter/v0.1.0`, `migrate/v0.8.1`, `migrate/v0.9.0`, `partition/v0.1.0`, `partition/partitionschema/v0.1.0`.

## The model

- sqlc writes the Go models. models adds what sqlc doesn't: a translatable
  label for every enum value, table, view and column, `Label()` on every
  enum type, a paged, searchable listing method for every relation whose
  name ends in `_view`, and a column set for each of those and for every
  report (a `:many` query whose name ends in `Report`, A10).
- models is five **trivial generators** (genx), with no program, plus four
  small runtime packages: `listing`, which the listing methods use,
  `option`, `column` and `table`. Nested modules with their own tags sit beside
  them: `migrate` (migrations and seeds), `counter` (counts and sums
  per period) and `partition` (large tables split by date). The root module imports neither.
- **Names are Go identifiers, not strings.** neozp's point is that a wrong
  name fails the build, not a code review. Use what models generates: the
  `L10n…` variables, sqlc's enum constants (`models.OrderStatusPaid`, never
  `"paid"`), `<Type>Columns` for a view's column names and labels,
  `<Query>Columns` for a report's. Where
  an API still takes a plain string (a listing's `Column`, a seed's
  `Name`, a counter's subject type and name), the app declares the name
  once, as a package-level value, and refers to it by identifier
  everywhere else.
- **models owns the interfaces UI packages need from it** (epistemer's rule,
  2026-11-16): `option.SelectOption`, `listing.Source`, `listing.Labeler`.
  A table or form package imports them; models imports no UI package. They read sqlc's codegen request, which sqlc writes as JSON
  (`gen: json:`) and the app's manifest names as the foreign domain
  `sqlc.request/v1`.
- `labels` writes `<dir>/zz_<package>.labels.json` (`labels/v1`); i18n's
  `labels` generator turns it into `<dir>/zz_<package>_i18n.go`, which
  declares the `L10n…` variables and `L10n(path)`. models never registers a
  key itself.
- `enums` writes `<dir>/zz_<package>_enums.go`, per enum type:
  `func (t <Type>) Label() i18n.TKer` (the value's variable, or nil),
  `func (t <Type>) Value() string` (`string(t)`),
  `MarshalText`/`UnmarshalText` (v0.5.0: they refuse a value the enum
  doesn't have, `models: "bogus" is not a value of OrderStatus`, so
  handlers' `ParamText` answers 400; `json.Marshal` of a null
  `Null<Type>` then fails) and
  `func All<Type>Options() []option.SelectOption` (every value in schema
  order, a new slice each call). So every enum value is an
  `option.SelectOption`.
- `pgx` (v0.5.0) writes `<dir>/zz_<package>_pgx.go` with
  `RegisterTypes(ctx context.Context, conn *pgx.Conn) error`: it loads
  every enum and its array (`public.order_status`, `public._order_status`)
  and registers them, which pgx needs to encode or scan `[]OrderStatus`.
  Wire it as `cfg.AfterConnect = models.RegisterTypes` on the
  `pgxpool.Config`; no hand-written `LoadTypes`. Only when an enum exists.
- `tables` (A15) writes `<dir>/zz_<package>_tables.go`: a `table.Name` for every
  table and view, named as sqlc's type and `Table` (`orders` is `models.OrderTable`,
  `app_order` is `models.AppOrderTable`). For packages that work on whole tables, such
  as `partition`: never write a table's name as a string for them.
- `views` writes `<dir>/zz_<package>_views.go`: a listing method on sqlc's
  `Queries` for every table or view whose SQL name ends in `_view`, an
  interface `Listings` of them all, and a `<Type>Columns` set per view
  (v0.4.0); then a `<Query>Columns` set per report (A10). Needs `sql_package: "pgx/v5"`, and since v0.4.0 `labels`, i18n's
  `labels` and (for an enum column) `enums`.

## What an app writes

```yaml
# sqlc.yaml: the request next to the Go models, same directory
version: "2"
sql:
  - engine: "postgresql"
    schema: "db/migrations"       # or one schema file; sqlc skips .down.sql
    queries: "db/query.sql"
    gen:
      go:
        package: "models"
        out: "models"
        sql_package: "pgx/v5"
        emit_all_enum_values: true
        emit_pointers_for_null_types: true  # optional since v0.5.0: *T
        overrides:                          # optional: column sets read them
          - db_type: "pg_catalog.numeric"
            go_type: {import: "github.com/shopspring/decimal", type: "Decimal"}
          - db_type: "pg_catalog.numeric"
            go_type: {import: "github.com/shopspring/decimal", type: "Decimal", pointer: true}
            nullable: true
          - db_type: "timestamptz"          # also "date", "pg_catalog.timestamp", "uuid", "pg_catalog.interval"
            go_type: {import: "time", type: "Time"}
          - db_type: "timestamptz"
            go_type: {import: "time", type: "Time", pointer: true}
            nullable: true
      json:
        out: "models"
        filename: "codegen_request.json"
```

sqlc v1.29.0 matches `db_type` spelled exactly `timestamptz`,
`pg_catalog.timestamp`, `date`, `uuid`, `pg_catalog.numeric`,
`pg_catalog.interval`, and **silently ignores** `pg_catalog.timestamptz`
and plain `timestamp`. With pointers on but no override, `date`,
`timestamp`, `timestamptz` and `uuid` stay pgtype; nullable enums stay
`Null<Type>`. Each nullable override needs its own `nullable: true` entry
with `pointer: true`.

```yaml
# genx.yaml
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
      generators: [labels, enums, views, pgx]   # views, pgx: pgx/v5 only
      params:
        table_prefix: app_          # omit the map form for all defaults
  - github.com/epistemer/i18n: [labels]
```

Plus a `//go:build genx` file with `_ "github.com/epistemer/models"` and
`_ "github.com/epistemer/i18n"`, in any package (with that package's name).
Commit the request, the generated files and `genx.lock`.

**First run:** code that imports the models package before sqlc wrote it
makes `go mod tidy` fail. Run `go mod tidy -e`, then `go tool genx`, then
`go mod tidy`.

## Parameters

| Parameter | Default | Rule |
|-----------|---------|------|
| `dir` | `models` | sqlc's `out`, from the module root; clean, relative, slash-separated |
| `package` | null: `dir`'s last element | sqlc's `package`; `^[A-Za-z_][A-Za-z0-9_]*$`, not `_`, not a keyword. Set it for a `dir` like `my-models` |
| `table_prefix` | `""` | Stripped from table and column names in variables, texts and **column keys**. Changing it later orphans translations |

## What it generates

| SQL | Key | Path | Variable |
|-----|-----|------|----------|
| enum `order_status` value `paid` | `enum.order_status.paid` | same | `L10nOrderStatusPaid` (`L10n` + sqlc's constant) |
| table `app_order_line` (prefix `app_`) | `table.app_order_line` | same | `L10nOrderLine` |
| its column `title` | `table.app_order_line.OrderLine_Title` | `table.app_order_line.title` | `L10nOrderLine_Title` |
| query `RevenueReport :many` (A10), its title | `table.revenue_report` | same | `L10nRevenueReport` |
| its column `fees` | `table.revenue_report.RevenueReport_Fees` | `table.revenue_report.fees` | `L10nRevenueReport_Fees` |

- `<T>`/`<C>` have one casing: split on `_`, upper-case the first ASCII
  letter of each part. **Not sqlc's**: `customer_id` → `CustomerId`.
- Keys are permanent: translations live under them. Paths are the SQL
  names, for generic code (an admin page) through `L10n(path)`.
- English text: the trimmed SQL comment, else the name made readable
  (`Order Line`); an enum value is the value made readable (v0.5.0,
  handlers' §13.3 rule: `in_review` → `In Review`, `credit-card` →
  `Credit Card`, `userID` → `User ID`, `!!` and `""` stay as they are).
  Keys didn't change; edited English keeps its edit.
- Name enum values in ASCII. sqlc drops any other character from the
  constant's name, the key and the English text keep it, and it is written as
  itself into generated files, where neozp's check refuses a letter outside
  ASCII. What people read is the label, which the app's admins translate.
- Use: `status.Label().T(ctx)`, `models.L10nOrder_Status.T(ctx)`. App
  code names the variable, never the key or path: a typo in a variable
  doesn't compile, a typo in `models.L10n("table.app_order.stauts")`
  returns nil at run time. `L10n(path)` is for generic code that already
  holds a path from data (an admin page walking the schema). For a `Null<Type>`, call
  `n.<Type>.Label()` when `n.Valid`. Values: sqlc's `All<Type>Values()`.
- Nothing empty is written: no labels file for a schema with no label, no
  enums file without enum types.

## Listings of views (`views`, v0.2.0)

```go
// For order_list_view (columns id, status, email, note, placed_at; sqlc's
// type OrderListView). import "github.com/epistemer/models/listing"
// List<Type> takes a listing.Source; a Query is its own Source.
// Column names are plain strings in listing; take them from the generated
// column set, so a renamed column breaks the build, not the page.
c := models.OrderListViewColumns
// What the program itself asks goes in column.Where (A14, v0.9.0): another
// view's column doesn't compile.
paid := column.Where(q.ListOrderListView, c.Status.Is(models.OrderStatusPaid), c.PlacedAt.From(monday))
rows, total, err := paid(ctx, listing.Query{
	Search:   "ann", SearchIn: []string{c.Email.Name, c.Note.Name}, // CAST(col AS text) ILIKE, OR'd, escaped
	Sort:     []listing.Sort{{Column: c.PlacedAt.Name, Desc: true}, {Column: c.ID.Name}}, // end on a unique column
	Limit:    20, Offset: 40, // 0: no limit
	NoTotal:  false,          // true (A6, v0.6.0): run no count, total is -1
})
// The app's own interface; sqlc declares Querier only with emit_interface: true.
type Q interface { models.Querier; models.Listings }
```

- **A filter that the program writes** (A14, v0.9.0) is a question to a column:
  `Is`, `Not`, `From`, `To`, `Before`, and `Has` on an array. Each gives a
  `column.Only[Row]`; take `...column.Only[Row]` in a helper that narrows one
  view, never a column's name. A value of another kind, a null or an unknown
  option panics there, so never pass what a person typed. `Only.Filter()` is the
  `listing.Filter` for a `Query` built by hand, and `Only.Value()` the value as
  a cell has it. An `Only` copies its value when it is asked.
- Package `github.com/epistemer/models/listing`: `Query`, `Filter`, `Op`
  (`Eq Ne Lt Le Gt Ge`, and `Has` for an array), `Sort`, `Build` (for generated code), `ErrQuery`,
  `Source` (`ListingQuery() Query`; a table implements it with its own
  state; a nil one panics) and `Labeler`
  (`LabelOf(ctx, id string) (string, bool, error)`: the text of the id a
  link column is filtered by, once per filter per request; rows get their
  text from the view's joins; the app implements it, nothing generates it).
- Column names are SQL names, checked against the view's columns: an
  unknown one is `ErrQuery`, never SQL, but only at run time. Write
  `c.Status.Name`, not `"status"`. A column the set leaves out (json,
  bytea) has no field; declare its name once as a package-level const. So are a search without
  `SearchIn`, a nil value (typed nils too; `IS NULL` isn't supported yet),
  a negative limit or offset. A non-nil value the driver encodes as NULL
  (`pgtype.Text{}`, `sql.NullString{}`) gives `col = NULL`: no rows.
- A value the column can't take (`"bogus"` for an enum) fails in pgx or
  PostgreSQL, not as `ErrQuery`: convert values by column type first (400
  vs 500). pgx encodes `any` by the column's type: sqlc's enum types,
  strings, numbers, `time.Time`.
- `total` counts the rows the search and filters match. The count query is
  skipped when the page tells it: `Limit` is 0 or more than the rows, and
  `Offset` is 0 or a row came back. Past the end it runs. Not one
  transaction; with rows, the total is never below `Offset` plus their
  number. `Query.NoTotal` (A6, v0.6.0) skips the count whatever the rows say
  and returns a total of `-1`: for a caller that never reads it, such as a
  remote select's suggestions.
- Paging is stable only when `Sort` ends on a column unique in the view
  (`id`); otherwise rows can repeat or vanish between pages.
- The search's leading `%` can't use a B-tree index; for a large view, a
  `pg_trgm` GIN index on `(col::text)` helps.
- The search matches PostgreSQL's text form: an enum's SQL value, not its
  label.
- Labels for a view's columns: `c.Status.Label`, or the `L10n<T>_<C>`
  variable.
- **Rows by what another table has of them** (A12, v0.8.0): hold it in
  the view as an array and filter with
  `c.Statuses.Has(models.OrderStatusPaid)` (A14; before v0.9.0
  `{Column: c.Statuses.Name, Op: listing.Has, Value: models.OrderStatusPaid}`)
  (`$n = ANY(col)`), never a query of the page's own. One value a filter; an
  empty or null array holds none. In the view: cast it
  (`ARRAY(SELECT o.status …)::order_status[]`), or sqlc types it
  `interface{}` and the set leaves it out; keep nulls out of it, which
  `[]string` can't scan; an array of an enum needs `RegisterTypes`.
- Not yet: `IN`, `IS NULL`, joins, building a `Query` from an HTTP request
  (the future admin-table package's job).

## Options (`option`, v0.3.0)

```go
type SelectOption interface { Value() string; Label() i18n.TKer } // github.com/epistemer/models/option
for _, o := range models.AllOrderStatusOptions() {
	fmt.Println(o.Value(), o.Label().T(ctx)) // "paid", its translation
}
```

A form or table package takes `[]option.SelectOption`; it never imports the
app's models package or names an enum type. An app declaring its own
`Value()` or `All<Type>Options` on an enum type no longer compiles.

For options whose label is data (rows, such as events by name), use
`option.Static(value, text string) option.SelectOption` (v0.5.0): its
`Label()` renders `text` in every locale and its `K()` is `""`. No
hand-written empty-key label type.

## Column sets (`column`, v0.4.0)

```go
c := models.OrderListViewColumns // import "github.com/epistemer/models/column"
c.Status.Name     // "status", the SQL name
c.Status.Label    // L10nOrderListView_Status
c.Status.Kind     // column.Enum (Text, Integer, Number, Bool, Date, Time, Enum, Many)
c.Status.Options  // AllOrderStatusOptions()
v := c.Note.Get(row) // column.Value{Null, Text, Int, Num, Bool, Time, Enum, Many}
```

- One field per column a kind takes, named as the row's field. Other types
  (json, bytea, interval, an array of arrays, of `uuid` or of another kind, or
  of a text type sqlc doesn't read: `"char"`, an unsized `bpchar`, `pg_catalog.text`)
  are left out, named in a comment.
- An array of text, integers or an enum is `column.Many` (A12, v0.8.0):
  `c.Statuses.Elem` is its values' kind, `Options` an enum's, `Value.Many` the
  values, nulls left out; a null array is `Null`. Its getter is
  `column.Each(column.<Elem>, …)`. Two `column.Value`s don't compare with `==`.
- Every other getter but an enum's is
  `column.Field(column.<Kind>, func(r <Type>) any { return r.<Field> })`
  (v0.5.0). It learns the field's Go type once, at package init, and reads
  pgtype types, `*T` from `emit_pointers_for_null_types`, and override
  types (anything with `driver.Valuer` such as `decimal.Decimal` or
  `uuid.UUID`, `time.Time`, named basic types like `type ID int64`,
  `[16]byte`). One views file serves every sqlc config. A type it can't
  read **panics at init** (`column: number can't read ids.Money`): any test
  importing the models package catches it.
- Nulls: a nil pointer, pgtype's `Valid` false, sqlc's `Null<Type>`: a
  table package never imports pgx.
- `numeric`: `Num` parsed from the exact digits (NaN, ±Inf) and the digits
  in `Text` (`decimal.Decimal` drops trailing zeros: `12.5`). `uuid`:
  canonical `Text`. An infinite date or time (pgtype only): zero `Time`,
  `Text` "infinity" or "-infinity". `date` is midnight UTC. `interval`
  takes no kind, even as `time.Duration`.
- A column holds what the schema knows; searchable, sortable, filter are
  the table package's (ui's `tables.Col`).
- Rows that **no table holds** (a worked-out price's steps, an import's answer):
  `column.Of(l10nStep, func(s Step) string { return s.Name })` (A11). **What
  the database holds always gets a view**, even when Go has the rows already:
  `column.Of(l10nQty, func(l models.OrderLine) int32 { return l.Qty })` is wrong,
  and `order_line_view` with `models.OrderLineViewColumns.Qty` is right.
  The label's key is the name and the returned type the kind; a nil pointer, a
  nil option and a zero time are null. A named type is read as Go stores it,
  not through its `Value()`; convert a `uint` or `uint64`, which panics.
  Rows to search or sort are a view's.
- An `overrides` entry on an enum column or enum type breaks the enum
  getter (compile error); everything else sqlc generates is read.
- A `"char"` column (PostgreSQL's one-byte type, not `char(n)`) panics at
  init without an override: cast it to `text` in the view or report.

## Reports (A10, ADR 0011)

A report adds up over dates that are asked for, so it is a query with
parameters, not a view. **Name the `:many` query `…Report` and never write
its columns by hand:**

```sql
-- name: RevenueReport :many
SELECT placed_at::date AS day, count(*) AS orders, sum(fee)::numeric AS fees
FROM app_order WHERE placed_at >= sqlc.arg(since) AND placed_at < sqlc.arg(until)
GROUP BY day ORDER BY day;
```

```go
rows, err := q.RevenueReport(ctx, models.RevenueReportParams{Since: since, Until: until})
c := models.RevenueReportColumns     // the same column.Column as a view's, over RevenueReportRow
c.Fees.Label, c.Fees.Get(rows[0])    // L10nRevenueReport_Fees; column.Value{Num, Text: "12.50"}
models.L10nRevenueReport.T(ctx)      // the title: "Revenue Report"
```

- No `List…` method, no `Listings` entry, no filter or sort: the app runs
  its own query. `:one`, `:exec` and other names get nothing.
- **Cast what the query computes.** Unless `sqlc.yaml` names a `database:`,
  sqlc types `sum(…)` as `bigint` NOT NULL whatever it adds (the query then
  fails on a fraction or a null), arithmetic as `int`, and gives `min`,
  `max` and `coalesce(sum(…), 0)` no type, which leaves the column out; the
  set's comment names it. Write `sum(fee)::numeric`,
  `max(placed_at)::timestamptz`.
- sqlc takes every cast for NOT NULL. A null `sum(fee)::numeric` reads as
  `Null` with `pgtype.Numeric`; with a `decimal.Decimal` override the query
  fails, so write `coalesce(sum(fee), 0)::numeric`.
- `RevenueReportRow` is sqlc's row. When the columns are exactly one table's
  or view's (`SELECT * FROM daily_totals WHERE …`), sqlc returns that
  struct (`DailyTotal`) and the set reads it.
- Labels follow the query's name in snake case (`HTTPFeesReport` is
  `http_fees_report`, `L10nHttpFeesReport`), prefix removed. The query's
  comment isn't the title; people edit that in the app.
- **Upgrading:** an app's existing `:many …Report` queries become reports.
  They get new labels, and with `views` a set, or a refusal that stops the
  run. Rename the query if it isn't a report.

## Migrations and seeds (`migrate`, migrate/v0.8.1)

A nested module, `github.com/epistemer/models/migrate` (its own tags,
`migrate/v0.7.0` to `migrate/v0.8.1`), on golang-migrate v4.20.1 and pgx v5.9.2. Install it
with `go get github.com/epistemer/models/migrate@latest`. The root module
doesn't import it.

```go
// db/migrations/NNNNNN_name.{up,down}.sql, also sqlc's schema
// (a comment after //go:embed would be read as a pattern):
//go:embed migrations/*.sql
var files embed.FS
func Migrations() fs.FS { m, _ := fs.Sub(files, "migrations"); return m }

m, err := migrate.New(ctx, pool, db.Migrations()) // *pgxpool.Pool; creates schema_migrations
defer m.Close()                                    // the pool stays the app's
err = m.Up(ctx)
err = m.Seed(ctx, demo, starterProducts()) // in order; each once per database

// A seed with no state is a package-level var: its name is written once, there.
var demo = migrate.Seed{Name: "demo shop", Run: func(ctx context.Context, tx pgx.Tx) error {
	return models.New(tx).AddCustomer(ctx, ...) // a pgx.Tx is sqlc's DBTX
}}
```

A seed may call the app's own functions (A8, `migrate/v0.8.0`), so its
rows pass the app's rules. When the app's transaction type runs hooks after
a commit, run them in `Ended` (`shop.In`, `catalog.AddStarterProducts` and
`Committed` stand for the app's own code):

```go
// A func, not a var: each call gets its own stx, so two Seed calls at once
// (parallel tests on migratetest.Pool) never share a transaction's hooks.
const starterProductsName = "starter products"

func starterProducts() migrate.Seed {
	var stx *shop.Tx
	return migrate.Seed{
		Name: starterProductsName,
		Run: func(ctx context.Context, tx pgx.Tx) error {
			stx = shop.In(tx)
			return catalog.AddStarterProducts(ctx, stx)
		},
		Ended: func(ctx context.Context, committed bool) {
			if committed {
				stx.Committed(ctx) // send messages, clear caches
			}
		},
	}
}
```

**Migrations**
- `Up`, `To(ctx, v)` (0 undoes everything) and `Status(ctx)`, which returns
  `{Version, Dirty, Latest, Skipped}` and has `.Current()`.
- `Force(ctx, v)` records `v` as applied and clean **without running any
  SQL** (0 means none applied). Use it only after you have looked at the
  database and repaired it by hand: force the last version that really is
  applied (usually one below the version that failed, when that file rolled back). Forcing past a
  file skips it, and records it as run; `Force(ctx, 0)` on a live database makes the next `Up`
  run every file again.
- **A file is atomic**: PostgreSQL runs it as one implicit transaction,
  unless it holds its own `BEGIN`/`COMMIT`, so don't put them in. A failed
  file leaves the database dirty, and every call wraps `ErrDirty` until
  `Force`.
- **An enum value can't be used in the file that adds it** (55P04). Put the
  first use in a later file.
- **A database newer than the files** (an older binary): `ErrAhead`.
- **A file at or below the database's version that never ran there** (since
  `migrate/v0.9.0`, A13): `ErrSkipped`, which names it, and `Current()` is
  false. It happens when branches with migrations are joined in another order
  than their numbers. Give the late one the next free number. For a database
  that must be kept, read the file against the newer ones and run it late, or
  make its changes by hand and then `Force` the version that it is at.
- **Running a skipped file late** (A13): `Up(ctx, migrate.AskSkipped(os.Stdin,
  os.Stdout))` names the files and asks `Run it now? [Y/n]`; without a terminal
  it stops, so it is safe in a program that also starts by itself.
  `Up(ctx, migrate.RunSkipped())` runs them without asking: use it only for
  databases that can be thrown away. They run first, the oldest before the
  others, and the version stays. One that fails leaves the database clean and
  still without it, and nothing after it runs. `To` takes no options.
- **The history** (A13): `m.Runs(ctx)` is every run, newest first, as
  `migrate.Run{Version, Name, Direction, StartedAt, FinishedAt, Error}`, with
  the directions `migrate.Up`, `Late`, `Down`, `Forced` and `Assumed` (taken as
  run, as every file of a database from before the record). `FinishedAt` is
  zero for a run that is under way or whose runner died. Rows of
  `schema_migrations_run` are never deleted: don't write to it.
- **Replicas starting together:** `Up`, `To` and `Seed` each hold the
  Migrator's advisory lock for the whole call, so a second runner waits as
  long as its context allows, then finds the work done. Each call takes a
  second connection from the pool for the lock, so the pool needs at least
  two. `Status` takes one connection and no lock, and reports `Dirty` while another runner is
  inside a migration.
- **A cancelled context** stops after the migration in progress and
  returns the context's error. The runner steps one migration at a time,
  because golang-migrate's `GracefulStop` races with itself.

**Seeds**
- `Seed` runs each seed once per database, in its own transaction, and
  records it by name in `schema_seeds`.
- It refuses `ErrNotCurrent` unless the database is current.
- A failing seed rolls back and isn't recorded; its error names the seed,
  as a failed commit's does (v0.8.0).
- **`Ended`** (optional, v0.8.0) is called once the seed's transaction has
  ended, `true` after the commit and `false` after a rollback, before the
  next seed begins. It isn't called for a seed already recorded, nor when
  `Run` panics. It can't fail the seed (the record is committed): a hook
  that fails is the app's to retry and record.
- **The commit can't be cancelled** (v0.8.1): once `Run` returns, it
  commits even on a cancelled context. If the commit still fails (a
  dropped connection), `Seed` asks the database whether the name is
  recorded and tells `Ended` the truth; when even that can't be told,
  `Ended` isn't called and the error says the outcome is unknown.
- `To(ctx, 0)` empties the record; a partial `To` keeps it. Write seeds to
  be safe to run again.
- **Not SQL only since v0.8.0:** reference data that must pass the app's
  rules (a shop's first products) may be a seed; plain reference data
  still goes in up-migrations. What lives outside PostgreSQL (auth and
  access users, groups and permissions in bbolt) isn't in the seed's
  transaction: write it from an after-commit hook in `Ended`, or seed it
  the app's own way.
- **A name is permanent**: renaming a seed runs it again. It is a plain
  `string`; write the literal only in the `Seed` var. An empty name, a
  name given twice in one call, or a nil `Run` is refused before anything
  runs.

**Tests** (`migrate/migratetest`)
- `Pool(t, url, migrations)` gives a database per test, with every
  migration applied, dropped at cleanup. It skips when `url` is `""`, and
  the role needs CREATEDB. A database per test is needed because
  extensions leak across schemas.
- `RoundTrip(t, url, migrations)` runs up, down and up again, and fails on
  any table, type, function or extension the downs leave.
- `Fixtures(t, pool, fsys, "*.sql")` loads SQL rows in one transaction.

## Counters per period (`counter`, counter/v0.1.0)

A nested module, `github.com/epistemer/models/counter` (A9, ADR 0010), on
pgx v5.9.2 and shopspring/decimal v1.4.0: a count and an exact sum per
subject, name and period, read and changed in the transaction of the event
that feeds it, for limits like "at most N orders, or this much money,
per day". `go get github.com/epistemer/models/counter@latest`.

```go
// Declared once, in the app's limits package. Subject.Type and Key.Name
// are plain strings in counter: a named type and one key builder keep the
// literals in one place, and a name nobody declared doesn't compile.
type counterName string

const (
	orders  counterName = "orders"
	refunds counterName = "refunds"
)

const customer = "customer" // the subject type

var cal = counter.In(cairo) // the app's zone, once; In(nil) panics

func customerKey(id string, n counterName, p counter.Period) counter.Key {
	return counter.Key{Subject: counter.Subject{Type: customer, ID: id}, Name: string(n), Period: p}
}

// In the event's transaction (a pgx.Tx):
day, err := cal.Period(counter.Day, now) // counter.Month too
k := customerKey(id, orders, day)
v, err := counter.Lock(ctx, tx, k) // []Value in the order of keys
if v[0].Count+1 > limit || v[0].Amount.Add(amount).GreaterThan(maxAmount) {
	return ErrOverLimit // the app's own declared error
}
err = counter.Add(ctx, tx, k, 1, amount) // count and amount may be negative
```

- **The table** is `counter.Schema` (`counters`): copy its text into an
  up-migration of the app's own; the package runs no DDL.
- **In the app's transaction.** `Get`, `Add` and `Lock` take a `pgx.Tx`,
  so an event that rolls back never counts. `Get` of a counter never fed
  is zero. Amounts are `numeric` and `decimal.Decimal`, never a float.
- **A limit check takes `Lock` first**, then reads its values, then
  `Add`s. Without it two transactions both read the old figure and both
  pass; `SELECT … FOR UPDATE` alone locks nothing for a counter that has
  no row yet. `Lock` creates a zero row where none exists. An app whose
  writers of the counter all take another lock first (the subject's
  own row) may rely on that one.
- **Lock order:** `Lock` sorts by subject type, subject id, name, then the
  period's text, so **a month before its days**. `Add` locks its row too:
  a transaction that adds to several counters without `Lock` adds in that
  order (the month, then the day), or it can deadlock against a `Lock`.
- **Periods** are dates, not instants: `Period.String()` is `2026-12-11`
  or `2026-12`, `ParsePeriod` reads it back (`ErrPeriod`), `Next()`,
  `Span()`, `IsZero()`. Make them with a `Calendar` in the app's zone, not
  by hand; a zero `Calendar` panics. A span other than `Day` or `Month` is
  `ErrSpan`.
- **Keys:** ids are text, and an empty subject id is allowed (the app's
  own settings); an empty subject type, name or period is `ErrKey`.
- No labels: nothing in `counter` is text a person sees.
- Not in v0.1.0: weeks and rolling windows; an API that adds to several
  counters at once (add in `Lock`'s order instead).

## Large tables, split by date (`partition`, A15)

A nested module, `github.com/epistemer/models/partition`, on pgx v5.9.2. It makes the
partitions of a table ahead of time and closes old ones. **Don't split a table for speed:** one plain table took
13,400 inserts a second at 100 million rows, and a wide one got 30% slower when split. Split what never
stops growing, for its backups, its disk and its upkeep: at some 100 GB, or early when nothing refers to its rows (a
log). Splitting later is one short transaction
([docs/partition.md](https://github.com/epistemer/models/blob/main/docs/partition.md) §8).

```sql
-- 1. partition.Schema, copied into a migration (SchemaDown into its .down). 2. The table:
create sequence orders_seq;
create table orders (
    id bigint primary key,                 -- from dated_id, when other tables refer to it
    placed_at timestamptz not null, state order_state not null
) partition by range (id);                 -- or by its own date or timestamptz column, when none does
create index on orders (placed_at);        -- every partition gets it, for good
select partition_follow('orders', 'placed_at');                          -- always of the key's day: a check on each partition
select partition_while_open('orders', 'waiting', '(state, placed_at)');  -- an index that closed ones don't keep
-- down: select partition_forget('orders'); drop table orders;
```

```sql
-- name: OrderInsert :one
insert into orders (id, placed_at, state) values (dated_id(@placed_at, 'orders_seq'), @placed_at, @state) returning id;
```

```go
var Orders = partition.Declare(models.OrderTable) // the generator `tables`

// Settings come from cfgx: partitionschema.Group(partitionschema.Table("orders")) in the schema.
type ordersPartitions struct{ s settings.PartitionsOrders }
func (o ordersPartitions) Size() partition.Size { return o.s.PartitionsOrdersSize() }
func (o ordersPartitions) Ahead() int           { return o.s.PartitionsOrdersAhead() }
func (o ordersPartitions) CloseAfterDays() int  { return o.s.PartitionsOrdersCloseAfterDays() }
func (o ordersPartitions) CloseTo() string      { return o.s.PartitionsOrdersCloseTo() }

parts, err := partition.New(ctx, pool, cfg, Orders.With(ordersPartitions{cfg})) // after the migrations, before serving
err = parts.Work(ctx) // from a job, every hour: closing runs in quiet_hours alone
```

- **Never write a partition in a migration**, and no default one: `New` and `Work` make them.
- **`close_to` can stop the whole table** for as long as a partition's files are copied (minutes for some GB on a slow
  disk): a cached plan locks every partition, also for `where id = $1`. Leave it empty where the app never rests.
- **Triggers:** those that run once a statement go on each partition too (PostgreSQL copies only the others), so a guard
  against `truncate` holds for each. Drop one with `select partition_trigger_drop('orders', 'no_truncate')`, and an index of
  `partition_while_open` with `select partition_index_drop('orders', 'waiting')`.
- **Give `New` every table** a migration calls `partition_follow` or `partition_while_open` for, or it returns `ErrSchema`.
- **Every query names the key's days**, or the id: `where id = $1`, `where id >= dated_id_floor(@since)`. One that names
  only `placed_at` reads one partition and locks them all. Test each with
  `partitiontest.AtMost(t, pool, 1, func(tx pgx.Tx) error { ... })`, and each table with `partitiontest.Check(t, pool, Orders)`,
  on `migratetest.Pool`. Deferred triggers run at the end of the func and count, so it does a whole transaction's work.
- **A row that finds no partition is refused** (23514). Before old rows are loaded: `parts.MakeSince(ctx, Orders, day)`. In
  tests that live on another day: `partition.WithClock`. `partition.WithLogger` says where the module logs what it did.
- **A key that others make** (an idempotency key) is unique only within a partition: keep it in a small table of its own.
- `ErrNotReady` from `Work` means fewer than two partitions are ready: tell somebody. A lock that wasn't given is no error.
  Nobody waits longer than about 100 ms for the module; `lock_wait` is its pause between two tries, not a lock's wait.
- A page lists `ListPartitionView`. Set `max_locks_per_transaction = 1024` in PostgreSQL.
- A function or trigger that runs for each row: `set plan_cache_mode = force_custom_plan` on it, or its kept plan locks every
  partition. Not for the whole database: it cost 22% of the speed.
- Partitions can't leave the database yet; nothing in the API does that.

## Refusals (the run stops, message starts `models:`)

A bad `dir` (also genx's path rules: `[A-Za-z0-9._-]`, no leading or
trailing `.`, no Windows reserved names) or `package`; two requests; a missing default schema; tables or
enums in another schema (pg_catalog, information_schema, pg_temp are
skipped); an enum name outside ASCII or with no Go name; a table or column
or view whose `<T>`/`<C>` is empty or not letters and digits (`"first
name"`, `app_` with prefix `app_`); two enums with one Go type (`user1` and
`user_1`, amendment A1); an enum whose `All<Type>Options` is another enum's
type (`x` and `all_x_options`, A3); two labels with one key, path or variable (`user1` and
`user_1`, or `app_user` and `user` with prefix `app_`, or sqlc's own
`value_1` + `!!` clash); a table, view, enum or query whose sqlc Go name starts
with `L10n`. `views` only, when a `_view` relation exists: another engine;
a `_view` name or column outside printable ASCII; a view with no columns;
two columns or two views with one Go name (`id`/`ID`); a query named
`List<Type>`; an enum typed `Listings`; a `<Type>Columns` that is already a
query's, relation's or enum's Go name; a query whose constant hides
`listing`, `column`, `context`, `append`, `len`, `nil`, `int64`, `string`, `error`,
`any`, `panic` or `true` (a query named `Len`). `views` only, for a report (A10; each message
ends with "or give the query a name that doesn't end in \"Report\""): another
engine; a name outside ASCII; `sqlc.embed`; fewer than two columns; a column
with no name, or a name that gives no Go identifier; two columns with one
field; a `<Query>Columns` or a label already taken (a view `revenue_report`
beside the query `RevenueReport`); an outer join or `coalesce` over exactly a
table's columns, where only sqlc's options decide the row's type. `enums` only (v0.5.0): a query whose constant hides
`fmt`, `i18n`, `option`, `string`, `error`, `nil` or `byte`. `pgx` only: an
enum typed `RegisterTypes`; a query whose constant hides `context`, `pgx`,
`string`, `error` or `nil`. `tables` only (A15): two tables with one name in the
singular, a `<Type>Table` that is taken, or a query named `Table`. Fix the schema (rename the column, drop the prefix clash); a
key is never written that means two things.

## Limits (not seen, so not followed)

For `views`: `sql_package` other than pgx/v5, `emit_methods_with_db_argument`,
`emit_exact_table_names` or `rename` on a `_view` relation,
`omit_unused_structs: true` with a `_view` relation no query uses, and a
table whose sqlc type is `Listings` (all compile errors). For `pgx`: an
enum array PostgreSQL didn't name `_<enum>` (a 63-byte name), or pgx
before v5.7.0. The app's own `MarshalText`, `UnmarshalText` or
`RegisterTypes` (redeclared). sqlc's `rename` and
non-default `initialisms` (compile error in the enums file), `omit_unused_structs: true` for an unused enum (`undefined:`), enum
`overrides` (`Label()` stays on sqlc's type), a `gen: go:` `out`/`package`
that differ from `dir`/`package`, several requests or schemas. Not in v1:
labels for enum types themselves (option lists for forms are in, see
Options).

## Testing an app

`genxtest.AssertGenerated(t)` covers the request (through `sqlc diff`) and
every generated file. `i18ntest` sets a translation on a generated key like
any other (see the i18n skill). Any test that imports the models package
also catches a column set `column.Field` can't read (it panics at init).

- **Migrations:** `migratetest.RoundTrip(t, os.Getenv("DATABASE_URL"),
  db.Migrations())` once per app, so every down undoes its up.
- **Queries, listings, seeds, counters:** `pool := migratetest.Pool(t, url,
  db.Migrations())` per test (skipped when `url` is `""`), then
  `migratetest.Fixtures(t, pool, fixtures, "*.sql")` for rows. Run the
  app's seeds with `migrate.New(ctx, pool, …)` and `Seed`, and call it
  twice to prove the second run skips them.
- **Counters:** begin a transaction on that pool, `Lock`/`Add`, roll back
  or commit, and `Get`. Two goroutines that `Lock` the same key and check
  one limit prove that only one passes. A test can also check that the
  migration file contains `counter.Schema`, so a newer module's table
  isn't missed.

## Working with Gemini (agy)

agy reads workspace skills from `.agents/skills/`, so this file has an
identical copy at `.agents/skills/models/SKILL.md`, and the repository's
`GEMINI.md` tells Gemini to read it. When you brief Gemini on models code, name
that path and ask it to read the file first; don't paste the file into the
brief.

## Keeping this skill current

This file lives in models's repository at `.claude/skills/models/SKILL.md`
(https://github.com/epistemer/models), with an identical copy for agy at
`.agents/skills/models/SKILL.md`. When the exported API changes, update this file
in the same pull request and copy it over the `.agents` copy. When you
prepare a release, bump the "Written for" line and add the new tag to the
line "Release tags this skill is written for:". CI (neozp's
`tools/agents/check`) fails when the copies differ, when the API changed but
this file didn't, and when a release or a pushed tag isn't on that line. Apps vendor
it with neozp's `tools/skills/sync`.
