# models — Developer Interface (v1, locked)

> Status: **locked by epistemer on 2026-11-14** (roadmap M1.5). Any change
> needs an amendment, recorded in §11 (A1–A15). This document covers what
> an app writes and what it gets back; why it is so is in
> [ADR 0001](adr/0001-models-on-sqlc.md), [ADR 0002](adr/0002-spike-s1-labels.md)
> and, for `views`, [ADR 0005](adr/0005-view-listings.md),
> [ADR 0007](adr/0007-column-sets-for-views.md),
> [ADR 0008](adr/0008-column-sets-read-any-field.md) and
> [ADR 0011](adr/0011-column-sets-for-reports.md).

## 0. Decisions

| # | Decision | Choice |
|---|----------|--------|
| D1 | What it is | Five trivial generators (genx) over sqlc's codegen request, and four runtime packages: `listing`, for the code `views` generates (A2), `option` (A3), `column` (A4) and `table` (A15). No program |
| D2 | App's choices | genx parameters (genx amendment A4): `dir`, `package`, `table_prefix` (§3) |
| D3 | Generators | `labels` writes a `labels/v1` file; `enums` writes `Label()`, `Value()` and `All<Type>Options()` for every enum type (A3); `views` writes a `List<Type>` method and a column set for every relation whose name ends in `_view` (§4), and a column set for every `:many` query whose name ends in `Report` (A10); `pgx` writes `RegisterTypes` (A5); `tables` writes the name of every table (A15) |
| D4 | Keys | `enum.<enum>.<value>`, `table.<table>`, `table.<table>.<T>_<C>` (§5.2); a report has a table's, under its query's name in snake case (A10) |
| D5 | Paths | The names in SQL: `enum.<enum>.<value>`, `table.<table>`, `table.<table>.<column>` (§5.2) |
| D6 | Variables | `L10n<Const>` for an enum value (`<Const>` is sqlc's constant), `L10n<T>` and `L10n<T>_<C>` for tables and columns (§5.2) |
| D7 | English text | The SQL comment, else the name made readable; an enum value made readable (A5, §5.3) |
| D8 | Scope | The request's default schema, one request per app, sqlc's default naming options (§7) |
| D9 | Versions | genx `v0.2.0` or later, i18n `v0.2.0` or later, sqlc requests of `v1.29.0`'s shape (`sqlc.request/v1`) |
| D10 | Module path | `github.com/epistemer/models`, package `models`, with only the metafile, its templates and a `doc.go`; packages `listing` (§4.4), `option` (§4.5), `column` (§4.6) and `table` (§4.11) |
| D11 | Migrations and seeds | The nested module `github.com/epistemer/models/migrate` runs an app's golang-migrate files and its seeds, and `migrate/migratetest` tests them (A7, §4.8, §4.9) |
| D12 | Counters | The nested module `github.com/epistemer/models/counter` keeps a count and a sum per subject and period in the app's transaction (A9, §4.10) |
| D13 | Partitions | The nested module `github.com/epistemer/models/partition` splits large tables by date; `partition/partitiontest` tests them, and the nested module `partition/partitionschema` declares their settings for cfgx (A15, §4.12 to §4.14) |

## 1. Principles

1. **Keys are permanent.** Every key is a function of names in SQL and the
   `table_prefix` parameter, and nothing else. A key that would mean two
   things stops the run; it is never written.
2. **Data, not Go, carries the labels.** The `labels` generator writes a
   `labels/v1` file; i18n's `labels` generator turns it into Go. models
   never registers an i18n key.
3. **sqlc stays the source of the models.** models adds methods to sqlc's
   types and declares nothing sqlc declares.
4. **Loud over silent.** What models can't match (§7) stops the run with a
   message naming the source, rather than writing a wrong name.

## 2. What an app writes

An app that already generates its models with sqlc adds four things.

**sqlc's request, next to its Go.** A `gen: json:` block beside `gen: go:`
in `sqlc.yaml`, writing into the same directory:

```yaml
version: "2"
sql:
  - engine: "postgresql"
    schema: "schema/"
    queries: "queries/"
    gen:
      go:
        package: "models"
        out: "models"
        sql_package: "pgx/v5"
        emit_all_enum_values: true   # optional: lists of an enum's values
      json:
        out: "models"
        filename: "codegen_request.json"
```

**The manifest, `genx.yaml`.** sqlc as a producer that emits the request as
a foreign file, models switched on with its parameters, and i18n's
generator after it:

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
        table_prefix: app_
  - github.com/epistemer/i18n: [labels]
```

The list form, `- github.com/epistemer/models: [labels, enums]`, uses every
default. `enums` needs `labels` and i18n's `labels`: its methods return the
variables those two declare. `views` needs them too, for its column sets'
labels (A4), and `enums` when a view or a report has an enum column, for
its options; its listings need sqlc's `sql_package: "pgx/v5"` (§7). `pgx` imports
`github.com/jackc/pgx/v5`, so the app's module needs it at v5.7.0 or
later; it reads no sqlc option and needs nothing else of models'.
`labels` works alone.

**A blank import**, so the module stays required and genx can find the
metafile (genx ADR 0003). The file goes in any package of the app and
carries that package's name; `main` here:

```go
//go:build genx

package main

import (
	_ "github.com/epistemer/i18n"
	_ "github.com/epistemer/models"
)
```

**Committed files.** `models/codegen_request.json`, the generated files
(§4) and `genx.lock` are committed, as genx expects. `go tool genx`
regenerates everything after a change to the schema, the queries or either
YAML file; `go tool genx check` in CI runs `sqlc diff` and compares every
generated file.

**Its migrations (A7), when it uses `migrate`.** Files named
`NNNNNN_name.up.sql` and `.down.sql` (golang-migrate's names, six digits)
in one directory, which is also sqlc's `schema:`:

```yaml
sql:
  - engine: "postgresql"
    schema: "db/migrations"   # sqlc skips the .down.sql files
    queries: "db/queries"
```

```go
//go:embed migrations/*.sql
var files embed.FS

// Migrations is the files at the root, as migrate.New takes them.
func Migrations() fs.FS { m, _ := fs.Sub(files, "migrations"); return m }
```

## 3. Parameters

Declared in models' metafile and set on its `use` entry (genx A4).

| Parameter | Default | Meaning |
|-----------|---------|---------|
| `dir` | `"models"` | The Go package's directory, relative to the module root: where sqlc writes its models and models writes its files. A string, slash-separated and clean: not empty, not absolute, no `.` or `..` element, no empty element, no trailing `/`. genx's rules for an output path (its §7) apply to it as well |
| `package` | `null` | The Go package's name: a string matching `^[A-Za-z_][A-Za-z0-9_]*$`, not `_` and not a Go keyword. `null` means the last element of `dir`, which must then meet the same rule. Set it when the directory's name doesn't (`my-models`), or the package's name differs from it |
| `table_prefix` | `""` | Removed from the front of table and column names, for variables, English text and column keys (§5.2). `""` removes nothing |

- `dir` and `package` must agree with sqlc's `out` and `package`; models
  can't see sqlc's Go options (§7).
- Both are checked on every run, with or without a request.
- **`table_prefix` is part of every column key.** Changing it after
  translations exist orphans them, as renaming a column would.
- **`table_prefix` reaches models' names only, not sqlc's.** sqlc keeps
  the prefix in every Go name: with tables `app_order` and
  `app_order_view` and `table_prefix: app_`, the labels' variables read
  `L10nOrder_Total`, but sqlc's types are `AppOrder` and `AppOrderView`, so
  the listing is `ListAppOrderView` and the column set
  `AppOrderViewColumns` (§4.3). One relation then has two names in Go.
  sqlc's own way out, a `rename` per relation, isn't followed by `views`
  (§7). So the trade-off is: a prefix keeps keys and labels
  short while Go names keep it, or tables without a prefix give one name
  everywhere (a table named after a reserved word, such as `user`, then
  needs another name or quoting in every query).

## 4. Generators

| Generator | Reads | Writes |
|-----------|-------|--------|
| `labels` | the one `sqlc.request/v1` file | `<dir>/zz_<package>.labels.json`, a `labels/v1` file |
| `enums` | the one `sqlc.request/v1` file | `<dir>/zz_<package>_enums.go` |
| `views` | the one `sqlc.request/v1` file | `<dir>/zz_<package>_views.go` |
| `pgx` | the one `sqlc.request/v1` file | `<dir>/zz_<package>_pgx.go` (A5) |
| `tables` | the one `sqlc.request/v1` file | `<dir>/zz_<package>_tables.go` (A15) |

With no request, neither writes anything. When the default schema gives no
label at all (no table or view, no enum value and no report), `labels` writes
nothing; with no enum type, `enums` and `pgx` write nothing; with no relation whose name
ends in `_view` and no report (§4.3), `views` writes nothing; with no table or view, `tables` writes nothing. Nothing empty is ever
written, because i18n would turn an empty labels file into Go with an
unused import. An enum with no values still gets its `Label()`, which
always returns nil.

All five make every check of §6 that isn't marked as one generator's own
(`enums`', `views`', `pgx`' or `tables`'), so each of them run without
`labels` refuses what `labels` would.

i18n's `labels` then writes `<dir>/zz_<package>_i18n.go`, which declares
every label's variable and `L10n(path)`.

### 4.1 The labels file

```json
{
  "domain": "labels/v1",
  "labels": [
    {"key": "enum.order_status.paid", "path": "enum.order_status.paid",
     "text": "paid", "var": "L10nOrderStatusPaid"},
    {"key": "table.app_order_line", "path": "table.app_order_line",
     "text": "Order Line", "var": "L10nOrderLine"},
    {"key": "table.app_order_line.OrderLine_Title", "path": "table.app_order_line.title",
     "text": "Title", "var": "L10nOrderLine_Title"}
  ],
  "package": {"dir": "<dir>", "name": "<package>"},
  "producer": "models"
}
```

Every label has all four fields. The order: each enum of the default schema
in the request's order with its values in theirs, then each table and view
in the request's order, each followed by its columns in the request's
order, then each report (A10) and its columns, in the request's order.
genx writes object keys sorted, as above, and indents its own way.

### 4.2 The enums file

```go
// Code generated from sqlc's request by github.com/epistemer/models. DO NOT EDIT.

package models

import (
	"fmt"

	"github.com/epistemer/i18n"
	"github.com/epistemer/models/option"
)

// Label returns the label of t, or nil when t isn't a value of OrderStatus.
func (t OrderStatus) Label() i18n.TKer {
	switch t {
	case OrderStatusPending:
		return L10nOrderStatusPending
	case OrderStatusPaid:
		return L10nOrderStatusPaid
	case OrderStatusShipped:
		return L10nOrderStatusShipped
	}
	return nil
}

// Value returns t as a string, for option.SelectOption.
func (t OrderStatus) Value() string { return string(t) }

// MarshalText returns t's value, or an error when t isn't a value of
// OrderStatus.
func (t OrderStatus) MarshalText() ([]byte, error) {
	if t.Label() == nil {
		return nil, fmt.Errorf("models: %q is not a value of OrderStatus", string(t))
	}
	return []byte(t), nil
}

// UnmarshalText sets t to text, or returns an error when text isn't a
// value of OrderStatus.
func (t *OrderStatus) UnmarshalText(text []byte) error {
	if OrderStatus(text).Label() == nil {
		return fmt.Errorf("models: %q is not a value of OrderStatus", string(text))
	}
	*t = OrderStatus(text)
	return nil
}

// AllOrderStatusOptions returns every value of OrderStatus, in the
// schema's order, as select options.
func AllOrderStatusOptions() []option.SelectOption {
	return []option.SelectOption{
		OrderStatusPending,
		OrderStatusPaid,
		OrderStatusShipped,
	}
}
```

- For each enum type, in the order of §4.1, on the type sqlc declares and
  with sqlc's constants: `Label()`, `Value()` (A3),
  `MarshalText()`, `UnmarshalText()` (A5) and `All<Type>Options()` (A3).
  Nothing else is declared. Every enum value is an `option.SelectOption`
  (§4.5).
- The text methods (A5) take exactly the enum's values in SQL, `""` only
  when the enum has it, and refuse any other text, case included, with
  `models: "bogus" is not a value of OrderStatus` and no sentinel.
  handlers' `ParamText` turns that into `ErrBadParam`, a 400, so a bad path
  parameter never reaches PostgreSQL. handlers' URL builders panic on a
  value that isn't the enum's (`handlers.Text`), a programming error.
  `encoding/json` uses the methods too, so marshalling a sqlc row whose
  nullable enum is null (`NullOrderStatus{}`, value `""`) fails unless
  `""` is a value. pgx doesn't use them.
- `All<Type>Options()` returns a new slice on every call; an enum with no
  values returns an empty one.
- `Null<Type>` gets no method: call `n.<Type>.Label()` when `n.Valid`.
- The value's string is `string(t)`, also `t.Value()`; the list of values
  is sqlc's `All<Type>Values()` (`emit_all_enum_values`).
- `i18n.TKer` is what i18n's `Key` returns; it renders with
  `.T(ctx)` and names its key with `.K()`.

### 4.3 The views file

Every table or view of the default schema whose SQL name ends in `_view`,
in the request's order, gets a method on sqlc's `Queries`. `<Type>` is
sqlc's type for the relation, `structName` of its name (sqlc makes names
singular, which leaves a name ending in `_view` alone except for its one
rule that ignores the end: a leading `oxen` becomes `ox`, so `oxen_view`
is `OxView`; a name starting with a digit gets sqlc's `_`, as in
`_1View`); each field is `structName` of a column's name. For a view `order_summary_view`:

```go
// Code generated from sqlc's request by github.com/epistemer/models. DO NOT EDIT.

package models

import (
	"context"

	"github.com/epistemer/models/listing"
)

// Listings is the listing methods of Queries, one per view.
type Listings interface {
	ListOrderSummaryView(ctx context.Context, src listing.Source) ([]OrderSummaryView, int64, error)
}

var _ Listings = (*Queries)(nil)

// ListOrderSummaryView returns the rows of order_summary_view
// that src selects, and how many rows its search and filters match.
func (q *Queries) ListOrderSummaryView(ctx context.Context, src listing.Source) ([]OrderSummaryView, int64, error) {
	if src == nil {
		panic("models: ListOrderSummaryView: src is nil")
	}
	lq := src.ListingQuery()
	rowsSQL, countSQL, args, err := listing.Build(lq, "order_summary_view",
		[]string{"id", "status", "total", "placed", "note"})
	// … runs rowsSQL through q.db (pgx/v5's DBTX), scanning each row into
	// &i.ID, &i.Status, &i.Total, &i.Placed, &i.Note; then countSQL, when
	// the rows can't tell the total.
}
```

- `src` is a `listing.Source` (A3): a `listing.Query` value, or a table
  package's own type. It is read once, and must not be nil (a nil `src`
  panics). A filter on an enum column takes the enum value, or an
  `option.SelectOption`'s `Value()`, not the option itself.
- An error from `listing.Build` returns before any query runs.
- The rows tell the total, and the count isn't run, when they end the
  listing: `Limit` is 0 or more than the rows returned, and either
  `Offset` is 0 or at least one row came back. The total is then
  `Offset` plus the number of rows. Otherwise the count runs; when rows
  came back, the total is never less than `Offset` plus their number. The
  two statements share no transaction.
- A query with `NoTotal` set (A6) never runs the count, and on success the
  total is `-1`, whatever the rows say (an error still returns `0`). A
  caller that sets it doesn't read the total. A `Source` that copies a
  `Query` field by field must copy `NoTotal`, or its callers get the count.
- An app embeds `Listings` in its own interface:
  `type Q interface { Querier; Listings }`.

**Column sets** (A4). Beside each `List<Type>`, the views file declares
`<Type>Columns`, a struct with one field per column a kind takes (§4.6),
named as the row's field and in the view's order:

```go
// OrderSummaryViewColumns are order_summary_view's columns, for a table package (A4).
// Left out, of a type no kind takes: meta (jsonb).
var OrderSummaryViewColumns = struct {
	ID     column.Column[OrderSummaryView]
	Status column.Column[OrderSummaryView]
	Note   column.Column[OrderSummaryView]
}{
	ID: column.Column[OrderSummaryView]{
		Name: "id", Label: L10nOrderSummaryView_Id, Kind: column.Integer,
		Get:  column.Field(column.Integer, func(r OrderSummaryView) any { return r.ID }),
	},
	Status: column.Column[OrderSummaryView]{
		Name: "status", Label: L10nOrderSummaryView_Status, Kind: column.Enum,
		Options: AllOrderStatusOptions(),
		Get:     func(r OrderSummaryView) column.Value { return column.Value{Enum: r.Status} },
	},
	Note: column.Column[OrderSummaryView]{
		Name: "note", Label: L10nOrderSummaryView_Note, Kind: column.Text,
		Get:  column.Field(column.Text, func(r OrderSummaryView) any { return r.Note }),
	},
}
```

- The kind comes from the column's SQL type:

  | SQL type | Kind | The value |
  |---|---|---|
  | `text`, `varchar`, `char`, `citext`, `name` | Text | `Text` |
  | `uuid` | Text | `Text`, canonical |
  | `int2`, `int4`, `int8` (and their aliases and serials) | Integer | `Int` |
  | `float4`, `float8` | Number | `Num` |
  | `numeric` | Number | `Num` parsed from its exact digits (NaN, ±Inf), and the digits in `Text` |
  | `bool` | Bool | `Bool` |
  | `date` | Date | `Time`, midnight UTC; an infinite one has zero `Time` and `Text` "infinity" or "-infinity" |
  | `timestamp`, `timestamptz` | Time | `Time`; infinite, as for `date` |
  | an enum of the default schema | Enum | `Enum`, the value; `Options` is `All<Type>Options()` |
  | a one-dimensional array of a Text type but `uuid`, of an Integer type or of an enum of the default schema (A12) | Many | `Many`, one value each as above; `Elem` is the values' kind, and `Options` an enum's |

- An array's getter is `column.Each` (§4.6, A12). Every other getter but
  an enum's is `column.Field` (§4.6, A5), which reads
  whatever Go type sqlc gives the field: pgtype's with sqlc's defaults,
  `*T` with `emit_pointers_for_null_types: true`, or an override's type
  (`decimal.Decimal`, `time.Time`, `uuid.UUID`, an app's
  `type ID int64`), each with a pointer when nullable. One views file
  serves every configuration, since sqlc's request carries none of its Go
  options. An enum column's getter reads `r.<Field>` or, when nullable,
  sqlc's `Null<Type>` (sqlc keeps it with pointers too).
- sqlc v1.29.0 matches an override's `db_type` spelled `timestamptz`,
  `pg_catalog.timestamp`, `date`, `uuid`, `pg_catalog.numeric` and
  `pg_catalog.interval`. It silently ignores `pg_catalog.timestamptz` and
  plain `timestamp`, and the field stays pgtype, which `Field` reads too.
  With pointers on but no override, `date`, `timestamp`, `timestamptz`
  and `uuid` stay pgtype.
- A null is `Value{Null: true}`: a nil pointer, pgtype's `Valid` false,
  or sqlc's `Null<Type>`.
- An array of arrays, of `uuid`, of another type, or of `"char"`, an unsized
  `bpchar`, or `text`, `citext` or `name` written with its schema, as
  `pg_catalog.text` (sqlc gives their values no Go type), an array column of PostgreSQL's own
  catalog (nor to it), and any other type
  (json, jsonb, bytea, interval, …), is left
  out, and the set's comment names it, with or without an override. It
  stays in the row and the listing.
- `Label` is the column's variable from the labels file (§5), so the set
  needs `labels` and i18n's `labels`; an enum column's `Options` needs
  `enums`.

**Reports** (A10, [ADR 0011](adr/0011-column-sets-for-reports.md)). A
report adds up over dates that are asked for, so it is a query with
parameters and not a view. Every `:many` query whose name ends in `Report`
is one, and the views file declares `<Query>Columns` for it, after the
views' sets and in the request's order:

```sql
-- name: OrdersReport :many
SELECT placed_at::date AS day, count(*) AS orders, sum(total)::numeric AS total
FROM app_order WHERE placed_at >= sqlc.arg(since) AND placed_at < sqlc.arg(until)
GROUP BY day ORDER BY day;
```

```go
// OrdersReportColumns are the OrdersReport query's columns, for a table package (A10).
var OrdersReportColumns = struct {
	Day    column.Column[OrdersReportRow]
	Orders column.Column[OrdersReportRow]
	Total  column.Column[OrdersReportRow]
}{
	Day: column.Column[OrdersReportRow]{
		Name: "day", Label: L10nOrdersReport_Day, Kind: column.Date,
		Get:  column.Field(column.Date, func(r OrdersReportRow) any { return r.Day }),
	},
	// …
}
```

- The app runs its own query, `q.OrdersReport(ctx, …)`. A report gets no
  `List<Type>`, no place in `Listings`, no filter and no sort. When the app
  has reports and no `_view` relation, the file declares no `Listings` and
  imports `column` only.
- Another command (`:one`, `:exec`, `:batchmany`, …) or a name that ends
  otherwise (`report` in lower case too) makes no report.
- The set is a view's: the same fields, kinds, options and getters, from the
  type and the nullability sqlc gives each column of the query. A column of
  a type no kind takes is left out and named in the comment.
- **The rows' type** is what sqlc v1.29.0 generates: `<Query>Row`, or a
  table's or a view's own struct when the query's columns are exactly its
  columns, in its order. The struct's name is then `structName` of the
  relation's name in sqlc's singular (`daily_totals` is `DailyTotal`).
- **sqlc types a query's expressions by its own rules**, unless its config
  names a `database:` to ask. Without one, `sum(…)` is `bigint` and NOT NULL
  whatever it adds, arithmetic is `int`, `min`, `max` and `coalesce(sum(…), 0)`
  have no type, and every cast is NOT NULL. So a report casts what it
  computes: `sum(total)::numeric`, `max(placed_at)::timestamptz`. An
  expression with no type is left out, and the comment says so. A sum that
  isn't cast is an Integer column whose query fails when a row holds a
  fraction or a null (§7).

### 4.4 Package listing

`github.com/epistemer/models/listing`, no dependencies outside the
standard library:

```go
// Query selects a page of a view's rows.
type Query struct {
	Search   string   // rows where a SearchIn column, as text, contains it, case ignored
	SearchIn []string // column names; needed when Search isn't ""
	Filters  []Filter // every one must hold
	Sort     []Sort   // in order
	Limit    int      // 0: no limit
	Offset   int
	NoTotal  bool // don't count the rows that match; List<Type> returns a total of -1 (A6)
}

type Filter struct {
	Column string
	Op     Op
	Value  any // passed to the driver, which encodes it by the column's type
}

type Op string

const (
	Eq Op = "="
	Ne Op = "<>"
	Lt Op = "<"
	Le Op = "<="
	Gt Op = ">"
	Ge Op = ">="

	// Has keeps the rows whose Column, an array, holds Value (A12).
	Has Op = "has"
)

type Sort struct {
	Column string
	Desc   bool
}

// Build returns the statement for a page of relation's rows and the
// statement counting the rows that match, with their arguments. For
// generated code.
func Build(q Query, relation string, columns []string) (rows, count string, args []any, err error)

// ErrQuery is wrapped by every error of Build.
var ErrQuery = errors.New("listing: bad query")

// Source gives the query of a listing (A3). Query implements it; so can a
// table package's own type.
type Source interface {
	ListingQuery() Query
}

// ListingQuery returns q, so a Query is its own Source.
func (q Query) ListingQuery() Query

// Labeler gives the text for the id a link column is filtered by, such as
// a customer's name for its id, and false when there is no such row. A
// table calls it once per link filter of a request, to show the chosen
// value; rows carry their own text through the view's joins (A3).
// Apps implement it; table packages call it. models generates none.
type Labeler interface {
	LabelOf(ctx context.Context, id string) (string, bool, error)
}
```

- Column names are SQL names and must be among `columns`, in `SearchIn`
  too when `Search` is `""`; a name that isn't is an error naming it. So is
  a `Search` with no `SearchIn` or holding a NUL, an `Op` not listed
  above, a `nil` `Value` (untyped, or a nil pointer, slice, map, channel,
  function or interface; kept free for a later `IS NULL`), a negative
  `Limit` or `Offset`, an empty `relation` or `columns`, a column listed
  twice in `columns`, and a name holding a NUL. A non-nil value that the
  driver encodes as NULL (`pgtype.Text{}`) matches nothing.
- `ErrQuery` covers the query's shape only. A value its column can't take
  (`"bogus"` for an enum, `"x"` for a date) fails in pgx or PostgreSQL;
  the caller converts values by the column's type first.
- `Has` (A12) is `$n = ANY("col")`: `Value` is one value of the array's
  kind, an enum's as for `Eq`. An empty array and a null one hold nothing. A
  column that isn't an array, or a slice for `Value`, fails in pgx or
  PostgreSQL, since `Build` knows the columns' names and not their types.
- The search matches PostgreSQL's text form of a value: an enum's SQL
  value, not its label; a timestamp in the session's time zone.
- `Limit` and `Offset` page by `Sort`, so stable pages need a `Sort` ending
  on a column that is unique in the view.
- The SQL is ADR 0005's D6: every identifier double-quoted with `"`
  doubled; the search a parenthesized group of `CAST(c AS text) ILIKE $n
  ESCAPE '\'` joined by `OR`, its text with `\`, then `%` and `_`,
  escaped; filters `AND`ed with it; `LIMIT` and `OFFSET` as integers. Its
  exact text isn't part of the contract.

### 4.5 Package option

`github.com/epistemer/models/option` (A3), which imports only i18n:

```go
// SelectOption is one choice of a select input or a table's filter: the
// value sent and stored, and its label for people. Every enum value
// implements it (§4.2).
type SelectOption interface {
	Value() string
	Label() i18n.TKer
}


// Static returns an option whose label is text from data, such as an
// event's name: its Label renders text in every locale, and its K is ""
// (A5).
func Static(value, text string) SelectOption
```

models owns this interface, and the form and table packages consume it,
so models depends on neither (ADR 0006). A data label has no key, so a
`Static` option's `Label().K()` is `""`.

### 4.6 Package column

`github.com/epistemer/models/column` (A4), which imports i18n, `option` and
`listing` (A14):

```go
type Kind uint8 // Text, Integer, Number, Bool, Date, Time, Enum, Many
func (k Kind) String() string

// Value is a cell's plain value: the field of its kind holds it, unless Null.
type Value struct {
	Null bool
	Text string              // Text; a numeric's exact digits; "infinity" or "-infinity" for an infinite Date or Time
	Int  int64               // Integer
	Num  float64             // Number
	Bool bool                // Bool
	Time time.Time           // Date (midnight UTC) and Time
	Enum option.SelectOption // Enum
	Many []Value             // Many: the values that aren't null, in the array's order (A12)
}

// Column is one column of rows R: a relation's, or a program's own (Of, A11).
type Column[R any] struct {
	Name    string                // its SQL name, or its label's key from Of
	Label   i18n.TKer
	Kind    Kind
	Elem    Kind                  // of a Many column, each value's kind (A12)
	Options []option.SelectOption // an enum's, in schema order, or an array of an enum's
	Get     func(R) Value
}

func UUID(b [16]byte) string     // canonical text, for generated getters
func Numeric(digits string) Value // a numeric from its exact digits, for generated getters
func Infinite(sign int8) Value    // an infinite date or time, for generated getters

// Field returns a getter that reads a row's field as kind k, for
// generated column sets (A5). It calls field once, on R's zero value, to
// learn the field's type, and panics there if k can't read that type.
func Field[R any](k Kind, field func(R) any) func(R) Value

// Each is Field for an array (A12): a getter that reads a row's field, a
// slice, as a Many value whose values are of kind elem: Text, Integer or
// Enum. It panics on another kind, and on a type it can't read.
func Each[R any](elem Kind, field func(R) any) func(R) Value

// Of declares a column of rows that no view has: what a program worked out
// or another system answered (A11). The label's key is its name, and what get
// returns gives its kind. Rows that the database holds get a view instead.
func Of[R, T any](label i18n.TKer, get func(R) T) Column[R]

// Only is a listing.Filter that knows whose rows it keeps, made by the
// methods of a column (A14).
type Only[R any] struct{ /* no exported fields */ }
func (o Only[R]) Filter() listing.Filter
func (o Only[R]) Value() Value // what the column is compared to, as a cell's value

func (c Column[R]) Is(v any) Only[R]     // = v
func (c Column[R]) Not(v any) Only[R]    // <> v, and not null
func (c Column[R]) From(v any) Only[R]   // v or more
func (c Column[R]) To(v any) Only[R]     // v or less
func (c Column[R]) Before(v any) Only[R] // less than v
func (c Column[R]) Has(v any) Only[R]    // a Many column that holds v

// Where narrows a listing method to the rows that each of only keeps,
// besides what its Source asks (A14).
func Where[R any](list func(context.Context, listing.Source) ([]R, int64, error), only ...Only[R]) func(context.Context, listing.Source) ([]R, int64, error)
```

What an `Only` takes (A14) is what `Field` reads for the column's kind, by the
two tables below, or for a `Many` column its `Elem`'s; and for an enum an
`option.SelectOption`, or what the driver writes as text, that is one of the
column's `Options`. The driver gets the value itself, but for an option that
isn't its `Value()` as a string, which it gets. Any other value panics where it
is asked, with the column's name: another kind, a null, an unknown option, `Has`
on a column of one value and any other question on one of many. So do text that
isn't a number for a `Number`, and an unsigned integer over an `int64`'s.

An `Only` keeps a copy of its value, and `Where` of its `Only`s, so neither
changes with the variables that a program asked with. The driver gets what a
pointer points to, or a pointer to the copy where only the pointer is a
`driver.Valuer`. `Where` panics without a listing method and on a zero `Only`,
and the method it returns panics on a nil `Source`.

What `Of` takes from `get` (A11), or a pointer to it, whose nil is null:

| `T` | Kind |
|---|---|
| an `option.SelectOption`, by value or as the interface | Enum; a nil one is null |
| `time.Time` | Time; a zero one is null |
| a string type | Text |
| an integer type but `uint` and `uint64`, whose values may not fit `Int`: convert them | Integer |
| a float type | Number |
| a bool type | Bool |

A named type is read as it is stored, even if it is a `driver.Valuer`: a
`type Cents int64` is an Integer of cents, whatever it writes to a database.
Any other type panics where the column is declared, a pointer to an interface
included, and so do a label with no key and a nil `get`.

What `Field` reads, for the field's type (A5, [ADR 0008](adr/0008-column-sets-read-any-field.md)):

| The field's type | Read as |
|---|---|
| a pointer | nil is `Null`; otherwise what it points to, by these rules |
| a `driver.Valuer`: every pgtype type, `decimal.Decimal`, `uuid.UUID`, an app's own | its `Value()`: nil is `Null`; otherwise that value, by these rules |
| `time.Time` | itself |
| a string, `[]byte`, bool, integer or float type, named or not (`type EventID int64`) | its value |
| `[16]byte`, named or not | a UUID, in canonical text |

What each kind takes:

| Kind | Takes |
|---|---|
| Text | a string, `[]byte`, a UUID |
| Integer | an integer |
| Number | a float or an integer; a string as a numeric's exact digits, as `Numeric` (`decimal.Decimal` and `pgtype.Numeric` both give one) |
| Bool | a bool |
| Date, Time | a `time.Time`; `"infinity"` or `"-infinity"` as `Infinite` |
| Enum | nothing: generated enum getters read the field themselves |
| Many | nothing: `Each` reads arrays |

`Each` reads a slice, named or not: a nil one is `Null`, and one with no
value has an empty `Many`. Each value of Text or Integer is read as above;
of Enum, it is an `option.SelectOption`, or a pointer to one. A null inside
is left out, and so is a nil pointer held as an option (A12). `Field` panics
on Many where it is declared, whatever the field.

- A type `Field` can't read, or a kind that can't take it, panics when the
  set is declared, which is when the models package is initialized: at
  the app's start, or in any test that imports it. The message names the
  kind and the type, `column: number can't read ids.Money`, and the stack
  names the set's line, which names the column.
- A `driver.Valuer` whose value its kind can't take, or whose `Value`
  fails, panics on that row, naming both types. Under the kinds `views`
  pairs them with (§4.3), pgtype's types, `decimal.Decimal` and
  `uuid.UUID` never do; a set built by hand with a wrong kind can.

A column holds what the schema knows, and nothing a page decides: whether
it is searched, sorted or filtered is the table package's (ADR 0007, ui's
S22). A column can be built by hand, for a test or for rows that don't come
from sqlc.

### 4.7 The pgx file

`pgx` (A5) writes `<dir>/zz_<package>_pgx.go` when the default schema has
an enum:

```go
// Code generated from sqlc's request by github.com/epistemer/models. DO NOT EDIT.

package models

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RegisterTypes registers every enum of the schema, and its array, with
// conn's type map, so pgx can encode and scan []OrderStatus. For
// pgxpool.Config.AfterConnect.
func RegisterTypes(ctx context.Context, conn *pgx.Conn) error {
	types, err := conn.LoadTypes(ctx, []string{
		"public.order_status", "public._order_status",
		"public.payment_method", "public._payment_method",
	})
	if err != nil {
		return err
	}
	conn.TypeMap().RegisterTypes(types)
	return nil
}
```

- Names are qualified with the request's default schema, in §4.1's order,
  each enum followed by its array, which PostgreSQL names `_` plus the
  enum's name. pgx matches names as written, so none is quoted.
- An app wires it as `cfg.AfterConnect = models.RegisterTypes` on its
  `pgxpool.Config`. It needs pgx v5.7.0 or later, which added `LoadTypes` and `Map.RegisterTypes`.
- `pgx` keeps `enums` free of the driver, so `labels` and `enums` still
  work on any `sql_package`.

### 4.8 Package migrate (A7)

`github.com/epistemer/models/migrate` is a nested module of its own. It
requires golang-migrate v4.20.1 or later and pgx v5.9.2 or later; models'
root module doesn't import it.

```go
// Migrator applies one app's migrations and seeds to one database.
type Migrator struct{ /* … */ }

// New takes the app's pool and its migrations: the files at the root of
// migrations, named as golang-migrate names them. New creates
// schema_migrations when it is missing, and holds one of the pool's
// connections until Close. (M1)
func New(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) (*Migrator, error)

// Up applies every migration not yet applied. Nothing to apply is no error.
// A file up to the database's version that never ran there is refused with
// ErrSkipped, unless an option says otherwise. (A13)
func (m *Migrator) Up(ctx context.Context, opts ...UpOption) error

// AskSkipped has Up name those files on out, and ask on in whether to run them
// now; an empty line is a yes. Where nobody can answer it is a no. (A13)
func AskSkipped(in io.Reader, out io.Writer) UpOption

// RunSkipped has Up run them without asking, the oldest first, before the new
// ones. (A13)
func RunSkipped() UpOption

// To migrates up or down to version; 0 undoes every migration.
func (m *Migrator) To(ctx context.Context, version uint) error

// Force records version as applied and clean without running anything, and
// every file up to it as run (A13): the way out of a dirty database, and of
// one that skipped a migration, once it was repaired by hand. 0 records that
// no migration is applied.
func (m *Migrator) Force(ctx context.Context, version uint) error

// Status reports the applied version, whether a failed migration left it
// dirty, the newest version in the files, and how many files up to the
// applied version never ran (A13).
func (m *Migrator) Status(ctx context.Context) (Status, error)

// Runs lists every migration that ran on the database, the newest first:
// those that failed, those that were undone and calls of Force too. A run is
// never deleted. (A13)
func (m *Migrator) Runs(ctx context.Context) ([]Run, error)

type Run struct {
	Version    uint
	Name       string // add_loans in 2_add_loans.up.sql
	Direction  Direction
	StartedAt  time.Time
	FinishedAt time.Time // zero while it runs, and when its runner died
	Error      string    // why it failed; empty when it didn't
}

type Direction string

const (
	Up      Direction = "up"
	Late    Direction = "late" // an up file, on a database past its version
	Down    Direction = "down"
	Forced  Direction = "forced"  // a call of Force
	Assumed Direction = "assumed" // taken as run, without a run on record
)

type Status struct {
	Version uint // 0: none applied
	Dirty   bool
	Latest  uint // the newest version in the files
	Skipped int  // how many files at or below Version never ran (A13)
}

// Current reports a clean database at Latest that skipped none of the files.
func (s Status) Current() bool

// Seed applies each seed not yet recorded, in order, each in its own
// transaction, and records its name in that transaction. (M2–M4)
func (m *Migrator) Seed(ctx context.Context, seeds ...Seed) error

// Seed is data an environment adds once: demo rows, a first organiser,
// a shop's first products. Run may use the app's sqlc queries (a
// pgx.Tx is their DBTX) or call the app's own functions over tx, so the
// data passes the app's rules. (M3, A8)
type Seed struct {
	Name string // permanent: renaming a seed runs it again
	Run  func(ctx context.Context, tx pgx.Tx) error
	// Ended, when set, is called once the transaction that Run was given
	// has ended: committed is true after its commit, and false after a
	// rollback, when Run or the commit failed. It is called before the
	// next seed begins, and not at all when Run wasn't called. (A8)
	Ended func(ctx context.Context, committed bool)
}

// Close gives back the connection New held; the pool stays the app's.
func (m *Migrator) Close() error

var (
	ErrDirty      = errors.New("migrate: the database is dirty")
	ErrAhead      = errors.New("migrate: the database is newer than the files")
	ErrSkipped    = errors.New("migrate: the database never ran a migration") // A13
	ErrNotCurrent = errors.New("migrate: migrations aren't current") // from Seed (M4)
)
```

**Migrations** run under golang-migrate's rules, as S3 measured them:

- Its table is `schema_migrations` in the pool's current schema. Its
  advisory lock is per database, schema and table.
- **A file runs as one implicit transaction.** When one statement fails,
  the file's earlier statements roll back with it. The database is left
  dirty at that version, and every later call returns an error wrapping
  `ErrDirty` that names the version, until `Force`.
- A file may not use an enum value that it adds itself
  (`ALTER TYPE … ADD VALUE`): PostgreSQL refuses it (SQLSTATE 55P04).
  The first use goes in a later file.
- `To(ctx, 0)` undoes every migration in turn (golang-migrate's `Down`).
- When the database's version is newer than every file, as with an older
  binary against a newer database, `Up` and `To` return an error wrapping
  `ErrAhead` that names both versions. `Status` reports it, with `Version`
  greater than `Latest`.
- **A skipped file (A13).** When a file at or below the database's version
  never ran on it, `Up` and `To` return an error wrapping `ErrSkipped` that
  names each such file, and nothing runs. `Status` counts them in `Skipped`,
  so `Current()` is false and `Seed` refuses.

  ```
  Migration 0006_add_loans never ran on this database, which is already at 0007.
  Run it now? [Y/n]
  ```

  That is `AskSkipped`. On a yes the skipped files run first, the oldest
  before the others, and then the new ones. On a no nothing runs, and `Up`
  returns `ErrSkipped`. So it does without asking when `in` is a file and no
  terminal, and when `in` ends without a line. Another word is asked again,
  twice. Other runners wait while the question is open, and the context's end
  closes it.
- **A file that runs late (A13)** was written before the newer ones that the
  database has, so it can fail on them, or undo a part of them. The database's
  version stays as it is. When the file fails, `Up` returns its error and runs
  nothing after it. The database stays clean and still lacks the file, so the
  next `Up` stops or asks again.
- **The record (A13)** is `schema_migrations_run(id, version, name, direction,
  started_at, finished_at, error)`, in the pool's current schema, one row per
  run. A row is written before its file runs and finished after it; one whose
  runner died stays without a finish. A database from before the record has
  its number alone: the first `Up`, `To` or `Force` writes every file up to
  that number as `assumed`, once.
- **Runners.** `Up`, `To` and `Seed` each hold one PostgreSQL advisory
  lock, the Migrator's, for the whole call, and check the database's state
  under it. A second runner, such as another replica starting, waits for
  the first as long as its context allows, then finds the work done. Each
  call takes a second connection from the pool for the lock, besides the
  one `New` holds, so the pool needs at least two. `Status` takes one for
  its reads, and no lock:
  while another runner is inside a migration, it reports that version as
  `Dirty`.
- **Stopping.** A cancelled context stops the run after the migration in
  progress (the runner moves one migration at a time and checks the context
  before each), and the call returns the context's error, never nil.
- `To` takes a version that is in the files, or 0; any other is refused
  before anything runs.

**Seeds:**

- The record is `schema_seeds(name text PRIMARY KEY, applied_at timestamptz NOT NULL)`
  in the pool's current schema. It is created by the first `Seed` call
  (M2).
- A second runner's `Seed` waits for the first (the Migrator's lock), then
  skips what the first one recorded.
- A name already recorded is skipped. An empty name, or one name given
  twice in a call, is refused before anything runs.
- Each seed's name is inserted and its `Run` called in one transaction. A
  failing `Run` rolls back both and stops the call; the seeds before it
  stay applied and recorded.
- `Seed` refuses (`ErrNotCurrent`) unless `Status().Current()`, so a seed
  never writes into an old schema (M4).
- **A seed that calls the app's functions (A8).** `Run` may hand `tx` to
  the app's own functions, wrapped in the app's transaction type, so the
  seed's rows pass the same rules as any other write. When that type runs
  hooks after a commit (queue a message, write to bbolt, clear a cache),
  `Ended` runs them: it is called after the commit or the rollback, so a
  hook sees what the database kept. `Ended` can't fail the seed, since its
  record is already committed: a hook that fails isn't tried again by
  `Seed`, and the app records its own retry. A panic in `Run` skips
  `Ended` and rolls the seed back.
- **Undoing:** `To(ctx, 0)` also empties `schema_seeds`, since every seeded
  row is gone with the tables. A partial `To` keeps the record, so a seed
  whose rows a down migration removed runs again only after `To(ctx, 0)`.
  Write seeds to be safe to run again (`ON CONFLICT DO NOTHING`) (M7).

`migrate` has no text a person sees, so it writes no labels.

### 4.9 Package migratetest (A7)

`github.com/epistemer/models/migrate/migratetest` gives an app's tests a
database of their own (M5, M8):

```go
// Pool creates a database for the test on the server of url, applies
// every migration, and returns a pool on it. The database is dropped at
// cleanup. url names a database the role can connect to, and the role
// needs CREATEDB. The test is skipped when url is "".
func Pool(t testing.TB, url string, migrations fs.FS) *pgxpool.Pool

// RoundTrip applies every migration, undoes them all, and applies them
// again, in a database of its own. It fails the test when a step fails,
// or when undoing them all leaves a table, view, type, sequence, function
// or extension behind. It is skipped when url is "".
func RoundTrip(t testing.TB, url string, migrations fs.FS)

// Fixtures runs each file of fixtures that matches pattern (fs.Glob), in
// name order, in one transaction on pool.
func Fixtures(t testing.TB, pool *pgxpool.Pool, fixtures fs.FS, pattern string)
```

A database per test isolates what a schema can't: S3 showed that a
second throwaway schema can't use an extension the first one created
(`CREATE EXTENSION` is per database). Eight databases are created in
parallel in about 1.1 s.

### 4.10 Package counter (A9)

`github.com/epistemer/models/counter` is a nested module of its own. It
requires pgx v5.9.2 or later and shopspring/decimal v1.4.0 or later;
models' root module doesn't import it. Why it is so is
[ADR 0010](adr/0010-counters-per-period.md).

```go
// Schema creates the table counters; the app copies it into a migration.
const Schema string

type Subject struct{ Type, ID string } // "customer" and "42"
type Key struct {
	Subject Subject
	Name    string // "orders"
	Period  Period
}
type Value struct {
	Count  int64
	Amount decimal.Decimal
}

// Get reads a counter; one never fed is zero.
func Get(ctx context.Context, tx pgx.Tx, k Key) (Value, error)

// Add adds to a counter; count and amount may be negative.
func Add(ctx context.Context, tx pgx.Tx, k Key, count int64, amount decimal.Decimal) error

// Lock takes each counter's row lock until the transaction ends, creating
// a zero counter where none exists, and returns the values in the order of
// keys. Counters are locked in one fixed order.
func Lock(ctx context.Context, tx pgx.Tx, keys ...Key) ([]Value, error)

type Span string // what a rule names
const (
	Day   Span = "day"
	Month Span = "month"
)

// Period is one day or one calendar month: a date, not an instant.
type Period struct{ /* … */ }
func (p Period) Span() Span
func (p Period) String() string // "2026-12-11", "2026-12"
func (p Period) Next() Period
func (p Period) IsZero() bool
func ParsePeriod(s string) (Period, error)

// Calendar turns instants into periods in the app's zone.
type Calendar struct{ /* … */ }
func In(loc *time.Location) Calendar // panics on nil
func (c Calendar) Period(span Span, t time.Time) (Period, error)

var (
	ErrKey    = errors.New("counter: incomplete key")   // no subject type, name or period
	ErrSpan   = errors.New("counter: unknown span")
	ErrPeriod = errors.New("counter: not a period")
)
```

- **In the app's transaction.** `Get`, `Add` and `Lock` take a `pgx.Tx`,
  so an event that rolls back never counts.
- **Exact.** The column is `numeric`; no float holds an amount.
- **A check against a limit** takes `Lock` first, then reads the values it
  returns and calls `Add`. Two transactions can't then both pass on the old
  figure. A `SELECT … FOR UPDATE` alone locks nothing for a counter that
  was never fed. An app whose writers of a counter all take another lock
  first (the subject's own row, say) may rely on that one.
- **Ids are text**, and an empty subject id is allowed (the app's own
  settings); an empty subject type or name is refused (`ErrKey`).
- The table refuses a period that isn't `YYYY-MM` or `YYYY-MM-DD`.
- `Lock` leaves a zero row behind for a counter it created.

`counter` has no text a person sees, so it writes no labels.

### 4.11 The tables file and package table (A15)

`tables` writes one variable for every table and view of the default schema:

```go
var (
	// ...
	ShopOrderTable = table.Of("shop_order")
)
```

- The variable is sqlc's Go type for the relation and `Table`: `orders` gives `OrderTable`.
  Like sqlc's types it keeps `table_prefix`.
- Its value is the name as the schema has it. A renamed table breaks the build of whoever
  uses the variable.
- sqlc's request doesn't tell a view from a table, so views get one too.
- The order is the request's.

```go
package table // import "github.com/epistemer/models/table"

type Name struct{ /* ... */ }  // comparable; the zero Name names none
func Of(sql string) Name       // for generated code
func (n Name) String() string  // the name in SQL, unquoted
```

### 4.12 Package partition (A15)

`github.com/epistemer/models/partition` is a nested module of its own, on pgx v5.9.2 and
PostgreSQL 14 or later, tested on 16 and 18. It splits a large table by date: it makes the partitions ahead of
time and closes old ones. When that is worth it, and why it is so, is [partition.md](partition.md).

**In the migration:** `Schema`, copied once, then for each table

```sql
create table orders (...) partition by range (id);                            -- one column: a date, a timestamptz, or a dated id
select partition_follow('orders', 'placed_at');                               -- this column falls on the key's day
select partition_while_open('orders', 'waiting', '(state, placed_at)');       -- an index of open partitions alone
```

| Function in SQL | Does |
|---|---|
| `dated_id(at timestamptz, seq regclass) bigint` | an id: the UTC day of `at` above 37 bits of the sequence |
| `dated_id_floor(day date) bigint`, `dated_id_day(id bigint) date` | a day's first id, and an id's day |
| `partition_follow(table, column)` | declares a date or timestamptz column that is always of the key's day; each partition gets a check of it |
| `partition_while_open(table, name, definition)` | declares an index that a partition loses when it closes, and makes it on the open ones there are |
| `partition_index_drop(table, name)` | takes that back |
| `partition_trigger_drop(table, name)` | drops a trigger from the table and its partitions, which have their own when it runs once a statement |
| `partition_forget(table)` | forgets a table's declarations, before a down migration drops it |

`partition_view` lists the partitions, for `ListPartitionView`: `name`, `parent`, `from_day` (null: from the beginning), `until_day`,
`state` (`open`, `closed`), `closed_at`, `row_count` (PostgreSQL's estimate), `size_bytes`, `tablespace`.

```go
const Schema, SchemaDown string

func Declare(t table.Name) *Table               // panics on the zero Name
func (t *Table) Name() table.Name
func (t *Table) With(s Settings) Set            // an Option of New; nil: the defaults

func New(ctx context.Context, pool *pgxpool.Pool, cfg Config, opts ...Option) (*Partitions, error) // cfg may be nil
func (p *Partitions) Work(ctx context.Context) error
func (p *Partitions) MakeSince(ctx context.Context, t *Table, day time.Time) error

type Option interface{ /* ... */ }              // a Set, WithClock, WithLogger
func WithClock(c Clock) Option                  // default: the computer's
func WithLogger(l *slog.Logger) Option          // default: slog.Default()
type Clock interface{ Now() time.Time }

type Size string // Week, Month, Quarter
type Settings interface { Size() Size; Ahead() int; CloseAfterDays() int; CloseTo() string }
type Config interface { PartitionsQuietHours() string; PartitionsQuietZone() *time.Location; PartitionsLockWait() time.Duration }
func ValidQuietHours(s string) error
const ( DefaultSize = Month; DefaultAhead = 3; DefaultCloseAfterDays = 90; DefaultQuietHours = "02:00-05:00"; DefaultLockWait = time.Second )

var ErrSchema, ErrNotReady error
```

- **`New`** checks each table against the database and makes what is missing. It fails with `ErrSchema`, which says what
  differs (a table that isn't split by one such column, that has a default partition, or that a migration declares and
  `New` isn't given), and with `ErrNotReady` when today has no partition and none can be made.
- **`Work`** makes the partitions of the days ahead at any hour, and closes and moves old ones in the quiet hours. An app
  calls it from a job **every hour**. It is safe twice at once and may be cut off anywhere.
- **It gives way.** PostgreSQL lets nobody past who waits for a lock, so no step waits longer than 100 ms for one that
  others would queue behind, or for all those of the tables that foreign keys go to and come from. It tries five times,
  `lock_wait` apart. Nobody else's transaction is ended for it. What
  gave way is tried again by the next call, and is an error, `ErrNotReady`, only while fewer than two partitions are ready
  after today's.
- **Partitions touch end to end.** The next one begins where the last one ends and goes to the next boundary of `size`
  as it is then. Names are `<table>_<first day>`, such as `orders_2026_03_01`.
- **Bounds are midnights in UTC,** whatever the quiet hours' zone is.
- **Closing** drops the indexes of `partition_while_open`, runs `vacuum (freeze, analyze)`, and moves the partition and its
  indexes to `close_to` if that is set. A closed partition takes every change. **While a partition is moved, the whole
  table can wait,** for as long as its files are copied.
- **Partitions that others made** are taken as they are, such as the old table of one that was split late. They get
  the checks of `partition_follow` and the table's triggers in the quiet hours.
- **Triggers that run once a statement** are put on each partition too, since PostgreSQL copies only those for each row
  and a partition can be written by its own name. `truncate` of the table fires them on the table and on every partition.
  A change to one, or switching it off, reaches the partitions there are in the next quiet hours; dropping one takes
  `partition_trigger_drop`.
- **`MakeSince`** makes what is missing from a day on, before the first partition and between those there are.
- **It needs** the tables' owner's rights, and sessions of its own: no pooler that shares one between
  transactions. PostgreSQL locks every partition of a table for a query that doesn't name the key's days, and on the sixth run of
  one that does: set `max_locks_per_transaction` to 1024. `New` logs a warning when the room is too small.
- Partitions don't leave the database yet. No name of the API stands for that before it is built.

### 4.13 Package partitiontest (A15)

```go
func Check(t testing.TB, pool *pgxpool.Pool, tables ...*partition.Table) // the test's own, migrated database
func AtMost(t testing.TB, pool *pgxpool.Pool, n int, fn func(tx pgx.Tx) error)
```

- `Check` makes a table's partitions, closes one and opens the next, as months go by.
- `AtMost` runs `fn` in a transaction that it rolls back, and fails when that locked more than `n` partitions of one
  table, when it touched no split table, or when a table has `n+1` partitions or fewer, since the test would then prove
  nothing. Deferred triggers and foreign keys run at the end of `fn` and count, so `fn` does all that they ask for. It judges what the queries say, not the plan PostgreSQL may keep of them.

### 4.14 Package partitionschema (A15)

A nested module, so that `partition` never imports cfgx.

```go
func Group(tables ...*dsl.GroupDef) *dsl.GroupDef // the group partitions: quiet_hours, quiet_zone, lock_wait
func Table(name string) *dsl.GroupDef             // one table's: size, ahead, close_after_days, close_to
```

Every key is Mutable, so the app needs a cfgx store. The generated settings satisfy `partition.Config`, and give each
table's four getters, `Partitions<Name>Size()` and so on, for a `partition.Settings` of four lines.

## 5. Labels

### 5.1 Naming functions

| Function | Does | Example |
|----------|------|---------|
| `strip(s)` | Removes `table_prefix` from the front of `s`, if `s` starts with it | `app_order_line` → `order_line` |
| `asciiPascal(s)` | Splits `s` on `_`, drops empty parts, upper-cases the first character of each part if it is an ASCII letter, and joins them | `order_line` → `OrderLine`, `user_id` → `UserId`, `2fa` → `2fa` |
| `readable(s)` | The same split, joined with spaces | `order_line` → `Order Line` |
| `snake(q)` | A query's name in snake case (A10): `_` between a lower-case letter or a digit and a capital, and before the last capital of a run that a lower-case letter follows; then all in lower case | `RevenueReport` → `revenue_report`, `HTTPTop10FeesReport` → `http_top10_fees_report` |
| `readableValue(v)` | For an enum value (A5): split at `.`, `_`, `-` and where lower case turns to upper, as handlers' §13.3; each word's first ASCII letter upper-cased; joined with spaces; `v` itself when no word is left | `in_review` → `In Review`, `userID` → `User ID`, `!!` → `!!` |
| `replace(v)` | sqlc's `EnumReplace`: `-`, `/`, `:` and `_` become `_`; other ASCII letters and digits stay; everything else goes | `cash:on:delivery` → `cash_on_delivery`, `caf§` → `caf` |
| `structName(s)` | sqlc's `StructName` with `initialisms: [id]`, for an ASCII `s`: every character that isn't an ASCII letter or digit becomes `_`; split on `_`; a part equal to `id` becomes `ID`, any other gets its first character upper-cased if it is a letter; join; prefix `_` if the result starts with a digit | `id_kind` → `IDKind`, `2fa_method` → `_2faMethod` |

### 5.2 Keys, paths and variables

For an enum `e` of the default schema, its Go type is `structName(e)`. Its
values are numbered as sqlc v1.29.0 does: with `seen` an empty set, for the
value `v` at index `i` (from 0), `r` is `replace(v)`; if `r` is empty or in
`seen`, `r` becomes `value_<i>`, without checking `seen` again; `r` is added
to `seen`. The constant is `structName(e + "_" + r)`.

sqlc doesn't check the numbered name: for the values `value_1` and `!!` it
declares `EValue1` twice, and its own Go doesn't compile. models refuses
the duplicate variable (§6).

| Label | Key | Path | Variable |
|-------|-----|------|----------|
| Enum `e`, value `v` | `enum.<e>.<v>` | `enum.<e>.<v>` | `L10n` + the constant |
| Table or view `t` | `table.<t>` | `table.<t>` | `L10n<T>` |
| Its column `c` | `table.<t>.<T>_<C>` | `table.<t>.<c>` | `L10n<T>_<C>` |
| Report `q` (A10), and its column `c` | a table's and its column's, with `snake(q)` as `<t>` | the same | the same |

where `<T>` is `asciiPascal(strip(t))` and `<C>` is `asciiPascal(strip(c))`. A
report's column `c` is the name it has in the query's result. Every column
has a label, one the set leaves out too, as a view's has.
`<e>`, `<v>`, `<t>` and `<c>` are the names in SQL, unchanged. Examples,
with `table_prefix: app_`:

| SQL | Key | Path | Variable |
|-----|-----|------|----------|
| `payment_method` value `pay_pal` at index 4, after `pay-pal` at index 3 | `enum.payment_method.pay_pal` | same | `L10nPaymentMethodValue4` |
| `app_order.customer_id` | `table.app_order.Order_CustomerId` | `table.app_order.customer_id` | `L10nOrder_CustomerId` |
| `app_order.app_ref` | `table.app_order.Order_Ref` | `table.app_order.app_ref` | `L10nOrder_Ref` |
| the query `RevenueReport` (A10) | `table.revenue_report` | same | `L10nRevenueReport` |
| its column `fees` | `table.revenue_report.RevenueReport_Fees` | `table.revenue_report.fees` | `L10nRevenueReport_Fees` |

`asciiPascal` isn't sqlc's naming: `customer_id` gives `CustomerId` where
sqlc's field is `CustomerID`, so no option of sqlc's changes a key. The
fixture ([testdata](../testdata/README.md)) covers every rule.

### 5.3 English text

| Label | Text |
|-------|------|
| Enum value | `readableValue(v)` (A5): `v` split at `.`, `_` and `-`, and where lower case turns to upper (a run of capitals stays one word: a capital followed by a lower-case letter starts a new word), each word's first letter upper-cased if it is an ASCII letter, joined with spaces; the value itself when that leaves no word, so an empty value keeps an empty text |
| Table, view, column | Its SQL comment with white space trimmed from both ends; if that leaves nothing, `readable(strip(name))`. White space is `\t`, `\n`, `\v`, `\f`, `\r`, U+0085 and the Unicode categories `Zs`, `Zl` and `Zp`, as the regular expression `[\t\n\v\f\r\x{85}\p{Z}]` |
| Report and its columns (A10) | `readable(strip(name))`: `RevenueReport` is `Revenue Report`. The query's comment isn't used: it is sqlc's doc comment for the Go method, written for the app's developers. sqlc's request carries no comment for a query's column |

Examples of an enum value's text: `in_review` → `In Review`,
`credit-card` → `Credit Card`, `bank/transfer` → `Bank/transfer`,
`cash:on:delivery` → `Cash:on:delivery`, `userID` → `User ID`,
`u2f` → `U2f`, `level_3` → `Level 3`, `caf§` → `Caf§`, `!!` → `!!`,
`''` → `''`. It is handlers' §13.3 rule, but for the first letter of a
word outside ASCII, which stays as it is.

The text is the default in the source language. People change it, and
translate it, in the running app (i18n); models never writes translations.

## 6. Refusals

Each stops the run, through genx, with a message that starts `models:` and
names the source; genx adds the generator and the input file. The cases are
the contract; their wording may get clearer without an amendment.

| Case | Example message |
|------|-----------------|
| `dir` isn't a string meeting §3's rule | `models: parameter dir "models/": not a clean relative slash-separated path` |
| `package` isn't a string meeting §3's rule, or is `null` with a `dir` whose last element doesn't | `models: parameter package: "my-models" is not a Go package name; set package` |
| More than one `sqlc.request/v1` file | `models: 2 sqlc requests; one is supported` |
| The request names a default schema it doesn't hold | `models: the default schema "public" isn't in the request` |
| A table, view or enum in a schema other than the default one, `pg_catalog`, `information_schema` and `pg_temp` | `models: schema "audit" has tables or enums; only the default schema "public" is supported` |
| An enum name with a character outside ASCII, or whose `structName` is empty | `models: enum "\u00e9tat": sqlc's Go name for it can't be derived` |
| A table, view or column whose `<T>` or `<C>` (§5.2) is empty or has a character that isn't a letter or a decimal digit (`[\p{L}\p{Nd}]`), so `L10n<T>` or `L10n<T>_<C>` isn't a Go identifier | `models: column "app_order"."first name" gives "First name", which isn't a Go identifier` |
| Two labels with one key, one path or one variable | `models: tables "app_user" and "user" both give the variable "L10nUser"` |
| Two enums with one Go type, `structName` of their names (A1) | `models: enum "user1" and enum "user_1" both give sqlc the Go type "User1"` |
| A table, view, enum or query of the default schema whose Go name in sqlc starts with `L10n`, which could clash with a variable: `structName` of its SQL name (sqlc may make a table's name singular, which doesn't change its start) | `models: table "l10n_note" gives sqlc the Go name "L10nNote"; names starting with "L10n" are reserved for labels` |

Made by `views` only (A2), and only when the request has a relation whose name
ends in `_view`:

| Case | Example message |
|------|-----------------|
| The request's engine isn't `postgresql` | `models: views need PostgreSQL; the request's engine is "mysql"` |
| A `_view` relation or one of its columns has a name with a character outside printable ASCII (a control character too), or a column whose `structName` is empty | `models: view "caf\u00e9_view": sqlc's Go name for it can't be derived` |
| A `_view` relation with no columns | `models: view "empty_view" has no columns` |
| Two columns of a `_view` relation with one `structName` (sqlc declares the field twice) | `models: view "dup_view": columns "id" and "ID" both give the field "ID"` |
| Two `_view` relations with one `<Type>` | `models: views "id_view" and "ID_view" both give sqlc the Go type "IDView"` |
| A query whose name, as written, is a method `List<Type>` | `models: query "ListOrderSummaryView" clashes with the listing method of view "order_summary_view"` |
| An enum whose `structName` is `Listings`, the type sqlc would then declare (a query named `Listings` gives a method and the constant `listings`, which don't clash) | `models: enum "listings" gives sqlc the Go name "Listings", which views declares` |
| A query whose sqlc constant (its name with the first letter lower-cased) hides a name the views file uses: `listing`, `column` (A4), `context`, `append`, `len`, `nil`, `int64`, `string`, `error`, `any` (A10), `panic` or `true` | `models: query "Listing" gives sqlc the constant "listing", which hides a name the views file uses` |
| A view's column set `<Type>Columns` (A4) is already the Go name of a query or its constant, a relation, or an enum, its `Null` type or one of its constants (A10) | `models: view "order_view": its column set "OrderViewColumns" is already a query's, a relation's or an enum's Go name` |

Made by `views` only (A10), for a report. Each message names the query and
ends with a way out that always works: `, or give the query a name that
doesn't end in "Report"`. The other generators don't refuse, since an app
may use them without `views`; `labels` then leaves the report's labels out.

| Case | Example message |
|------|-----------------|
| The request's engine isn't `postgresql` | `models: query "FeesReport": a report's columns need PostgreSQL, and the request's engine is "mysql"; leave views out of the generators…` |
| A query's name that isn't ASCII letters, digits and `_`, or starts with a digit, or has nothing left after `table_prefix` | `models: query "Daily-FeesReport": a report's name has only ASCII letters, digits and _, and starts with no digit; rename it…` |
| A `sqlc.embed`, whose field is a struct | `models: query "FeesReport": its row has a struct from sqlc.embed, not a column; select that table's columns by name…` |
| No column, or one: sqlc then returns bare values | `models: query "FeesReport": it returns one column, so sqlc gives it a bare value and no row type; select a second column…` |
| A column with no name | `models: query "FeesReport": its column 2 has no name; name it with AS…` |
| A column whose name isn't printable ASCII, or whose `structName` or `<C>` isn't a Go identifier | `models: query "FeesReport": its column "Total (EGP)" gives no Go identifier; name it with AS, in letters, digits and _…` |
| Two columns with one field | `models: query "FeesReport": its columns "count" and "count" both give the field "Count"; name them apart with AS…` |
| The set's name `<Query>Columns` is already the Go name of a query or its constant, a relation, or an enum, its `Null` type or one of its constants | `models: query "FeesReport": its column set "FeesReportColumns" is already a query's, a relation's or an enum's Go name; rename one…` |
| The columns are exactly a table's but for a null or a type, so sqlc's Go options (which models can't see) decide whether it reuses the table's struct: an outer join, or `coalesce(fee, 0) AS fee` | `models: query "FeesReport": whether sqlc returns table "days"'s struct or "FeesReportRow" depends on its Go options, which models can't see; add a column or rename one with AS…` |
| A label with the key, the path or the variable of another: a table or view `fees_report`, another report, an enum's value | `models: table "fees_report" and query "FeesReport" both give the key "table.fees_report"; rename one…` |
| A query whose constant hides a name the file uses. With no `_view` relation those are `column`, `any` and `true` | `models: query "Any" gives sqlc the constant "any", which hides a name the views file uses` |

Made by `enums` only (A5), and only when the default schema has an enum:

| Case | Example message |
|------|-----------------|
| A query whose sqlc constant hides a name the enums file uses: `fmt`, `i18n`, `option`, `string`, `error`, `nil` or `byte` | `models: query "Fmt" gives sqlc the constant "fmt", which hides a name the enums file uses` |

Made by `pgx` only (A5), and only when the default schema has an enum:

| Case | Example message |
|------|-----------------|
| An enum whose Go type is `RegisterTypes` | `models: enum "register_types" gives sqlc the Go name "RegisterTypes", which pgx declares` |
| A query whose sqlc constant hides a name the pgx file uses: `context`, `pgx`, `string`, `error` or `nil` | `models: query "Pgx" gives sqlc the constant "pgx", which hides a name the pgx file uses` |

Made by `tables` only (A15), and only when the default schema has a table or a view:

| Case | Example message |
|------|-----------------|
| A table or view whose name has a character outside printable ASCII, or whose `structName`, in the singular, is empty (`s`) | `models: table "caf\u00e9": sqlc's Go name for it can't be derived` |
| A variable `<Type>Table` that is already the Go name of a query or its constant, a relation, or an enum, its `Null` type or one of its constants | `models: table "note": its name's variable "NoteTable" is already a query's, a relation's or an enum's Go name` |
| Two tables with one variable: sqlc makes names singular | `models: tables "note" and "notes" both give the variable "NoteTable"` |
| A query whose sqlc constant hides `table` | `models: query "Table" gives sqlc the constant "table", which hides a name the tables file uses` |

Made by every generator, like the shared cases above it (A3):

| Case | Example message |
|------|-----------------|
| An enum whose `All<Type>Options` is another enum's Go type or one of sqlc's enum constants | `models: enum "x" gives the function "AllXOptions", which is enum "all_x_options"'s Go type` |

Where `asciiPascal` also collides (`user_1` and `user1`), the shared refusal
of two labels with one key or variable stops the run first.

genx itself refuses an unknown parameter, a value of the wrong JSON type
(genx A4), and an output path its §7 rejects.

## 7. Limits

What models doesn't see, so doesn't follow. Each ends in a compile error,
a refusal, or a method nothing calls; never in a wrong key.

| sqlc option or case | Effect |
|---------------------|--------|
| `rename` or a non-default `initialisms` that changes an enum type's name | `zz_<package>_enums.go` doesn't compile: `undefined: <Type>` |
| The same, changing a constant's name | `zz_<package>_enums.go` doesn't compile: `undefined: <Const>`. Keys are unaffected |
| `omit_unused_structs: true`, when an enum isn't used by any query | sqlc leaves the type out: `undefined: <Type>` |
| An `overrides` entry for an enum's database type | sqlc still declares the enum's type, so `Label()` compiles, but the fields and parameters it overrides have the other type, which has no `Label()` |
| (A7) Migrations in another format (goose, Atlas, one `schema.sql`) | Not read; rename them to golang-migrate's names |
| (A7) Another engine | `migrate` runs on PostgreSQL only, as `views` does |
| (A7) An enum value added and used in one file | PostgreSQL refuses it (55P04); use it in a later file |
| (A7) A seed that writes outside its transaction (bbolt, auth, a mail) | Not rolled back with it. Make that write in `Ended` once the seed committed (A8); `Seed` doesn't retry it |
| (A7) A test role without CREATEDB | `migratetest` fails the test and says so |
| `out` or `package` in `gen: go:` that differ from `dir` and `package` | models' files land in another directory or package: `zz_<package>_enums.go` doesn't compile there, and labels sit apart from the models |
| A second `sql:` block whose request is also declared in `genx.yaml` | Refused (§6). One whose request isn't declared is never seen |
| Tables or enums in another schema | Refused (§6) |
| `sql_package` other than `pgx/v5` | `zz_<package>_views.go` doesn't compile: sqlc's `DBTX` has no `Query` |
| `rename`, a non-default `initialisms` or `emit_exact_table_names` that change a `_view` relation's type or a field's name | `zz_<package>_views.go` doesn't compile: `undefined: <Type>` or `has no field` |
| `omit_unused_structs: true` and no query uses the view | `undefined: <Type>` |
| A column `overrides` entry | The field has the override's type; it scans if that type can scan the column |
| A method `Value` on an enum type, or a package-level `All<Type>Options`, of the app's own (A3); a table whose sqlc type, made singular, is `All<Type>Options` | `Value redeclared` or `All<Type>Options redeclared`. An enum type can't also be a `driver.Valuer`, whose `Value` has another signature |
| `emit_methods_with_db_argument: true` | `Queries` has no `db`: `zz_<package>_views.go` doesn't compile |
| A table whose sqlc type is `Listings` (sqlc's singular of its name, which models can't compute) | `Listings redeclared` |
| An `overrides` entry on a `_view` relation's enum column, or on an enum's type (A5) | the field isn't `<Type>` or `Null<Type>`: the enum column's getter in `zz_<package>_views.go` doesn't compile |
| An override over a kind-taking SQL type whose Go type `Field` can't read (a struct that isn't a `driver.Valuer`) (A5) | `column.Field` panics when the models package is initialized, naming the kind and the type |
| An override over an array that takes a kind, whose Go type isn't a slice of what its kind reads (`pgtype.Array[T]`, a pointer to a slice) (A12) | `column.Each` panics when the models package is initialized, naming the type |
| A null inside an array of a view (A12) | sqlc's `[]string` can't scan it, and the listing fails: filter it out in the view (`array_agg(x) FILTER (WHERE x IS NOT NULL)`), or override the column with `go_type: {type: string, pointer: true, slice: true}` |
| An aggregate with no cast in a view, such as `array_agg(o.id) AS order_ids` (A12) | sqlc can't tell its type: the field is `interface{}` and the column is left out. Cast it: `::bigint[]` |
| A view with an array of an enum, on a pool without `RegisterTypes` (A12) | pgx can't scan `[]<Type>`: set `RegisterTypes` as `AfterConnect` |
| A method `MarshalText` or `UnmarshalText` on an enum type, of the app's own (A5) | `MarshalText redeclared` |
| An enum whose array PostgreSQL didn't name `_<enum>` (a name of 63 bytes, or a clash) (A5) | `RegisterTypes` fails on connect, from pgx's `LoadTypes` |
| A function `RegisterTypes` of the app's own in the package, or a table whose sqlc type, made singular, is `RegisterTypes` (A5) | `RegisterTypes redeclared` |
| `pgx` with pgx older than v5.7.0 (A5) | `conn.LoadTypes undefined` |
| `views` without `labels` and i18n's `labels`, or without `enums` for a view or a report with an enum column (A4, A10) | `undefined: L10n…` or `undefined: All<Type>Options` |
| (A10) A sum in a report that isn't cast | sqlc types it `int64`, so the set's column is an Integer; the query fails on a fraction or a null, `cannot scan NULL into *int64`. Cast it: `sum(total)::numeric` |
| (A10) A cast sum that is null, with an override whose Go type can't hold a null (`decimal.Decimal`): sqlc takes every cast for NOT NULL | The query fails when a group has no value. Write `coalesce(sum(total), 0)::numeric`. With sqlc's default, `pgtype.Numeric`, the column is `Null` |
| (A10) `emit_exact_table_names`, `inflection_exclude_table_names` or `rename`, or a null and a not-null override with one Go type, for a report whose columns are exactly a table's | The set has the wrong row type: `undefined: <Type>`, or a compile error where the rows are used |
| (A10) `emit_result_struct_pointers: true` | sqlc returns `[]*<Query>Row`, and the set reads a `<Query>Row`: pass `*row` |
| (A10) A `<Query>Columns` of the app's own in the package | `<Query>Columns redeclared`: delete the hand-written one |
| (A10) `labels` without `views` | The reports' labels are written, and nothing uses them |
| (A10) A `"char"` column (PostgreSQL's one-byte type, not `char(n)`) in a `_view` relation or a report, with no override | sqlc gives the field `interface{}`, and `column.Field` panics when the models package is initialized. Cast it to `text` |

## 8. Testing an app

- `genxtest.AssertGenerated(t)` fails when any generated file, the request
  included (through `sqlc diff`), is stale.
- `i18ntest` sets a translation on a generated key and checks the rendered
  text, through `Label()` or a variable or `L10n(path)`, like any other key.

## 9. Not in v1

Parameters that mirror sqlc's `rename` and `initialisms`; several requests
or schemas; labels for an enum type itself. The roadmap's backlog orders
them.

## 10. What a change to this document means

| Change | Means |
|--------|-------|
| A key's rule (§5.2), the prefix's role, the English text's rule | A new major version: keys would move under existing translations |
| A variable's, a path's or a file's name | A new major version: apps' code refers to them |
| A new refusal | An amendment; it can break an app that ran before |
| A new parameter with a default that keeps today's output | An amendment, minor version |
| A message's wording | Nothing: §6 lists cases, not wording |

## 11. Amendments

### A1. Two enums with one Go type (2026-11-14, before v0.1.0)

The release review found that two enums whose names give one
`structName`, such as `user1` and `user_1`, pass every check of §6 when
their values differ, and `enums` then writes two `Label()` methods on one
type. sqlc declares that type twice too, so the app never compiled. §6 now
refuses it, naming both enums. A clarification under Principle 4, made by
Claude as owner before any release; it can be overturned.

`dir`'s element rules (§3, genx §7) are now also checked by models itself,
so a bad `dir` is refused on runs that write nothing, as §3 says.

### A2. Listings of views (2026-11-15, for v0.2.0)

Approved by epistemer on 2026-11-15; the design is
[ADR 0005](adr/0005-view-listings.md). A third generator, `views` (§4.3),
and package `listing` (§4.4), with their refusals (§6) and limits (§7).
It changes nothing an app on v0.1.0 writes or gets: `views` runs only when
switched on. A new generator and package: a minor version, `v0.2.0`.

Clarified while building it (M5.4, review 0010), by Claude as owner: a
query named `Listings` isn't refused, since sqlc declares no type for it;
the floor on the total (§4.3) holds only when rows came back, so a page
past the end reports the count; `oxen` names follow sqlc's singular rule;
a control character in a name is refused, like one outside ASCII; and the
refusal of a query constant covers every name the file uses, not only
`listing`. Each refuses only apps whose generated code couldn't compile.

### A3. Interfaces for UI packages (2026-11-16, for v0.3.0)

Decided by epistemer on 2026-11-16; the design is
[ADR 0006](adr/0006-interfaces-for-ui-packages.md). What a model
layer needs from table and form packages is now an interface models owns:
package `option` with `SelectOption` (§4.5); `Value()` and
`All<Type>Options()` on every enum type (§4.2); `listing.Source`, which
`List<Type>` now takes, and `listing.Labeler` (§4.3, §4.4); with one
refusal (§6) and one limit (§7). `List<Type>`'s parameter type changes, and
the enums file gains declarations: a minor version, `v0.3.0`, under v0's
rules.

### A4. Column sets for views (2026-11-22, for v0.4.0)

Accepted by epistemer on 2026-11-22 with the defaults of M1–M5, from ui's
design of tables (its D7.4):
package `column` (`Kind`, `Value`, `Column[R]`), and a `<Type>Columns`
set the `views` generator writes beside each `List<Type>`. The design is
[ADR 0007](adr/0007-column-sets-for-views.md). A new package and new
declarations: a minor version, `v0.4.0`. §4.3 and §4.6 state it.


### A5. Confab iteration 1 (2026-11-24, for v0.5.0)

> **Locked by epistemer on 2026-11-24, with every default** (A5.1a–c,
> A5.3a–b). From Confab's iteration 1 (findings F5, F28, F15, F8, F19)
> and epistemer's answers of 2026-11-24 on the board item "models: API
> questions from Confab iteration 1". The board's M1–M5 are A5.1–A5.5
> here, since M1–M6 name this repository's milestones. §0, §2, §4, §5.3,
> §6 and §7 state it; the text below is the record of what was locked.

New declarations and a changed English text: a minor version, `v0.5.0`,
under v0's rules. §10 calls a change to the English text's rule a new
major version; that line is for v1, and A5.5 ships as a minor by
epistemer's decision.

#### A5.1 Column sets read any field type sqlc generates (M1, F5)

The design is [ADR 0008](adr/0008-column-sets-read-any-field.md). sqlc's
request carries none of its Go options, so one views file must compile
whether or not the app sets `emit_pointers_for_null_types` or
`overrides`. Every getter but an enum's hands its field to a new function
of package `column`:

```go
// Field returns a getter that reads a row's field as kind k, for
// generated column sets (A5). It calls field once, on R's zero value, to
// learn the field's type, and panics there if k can't read that type.
func Field[R any](k Kind, field func(R) any) func(R) Value
```

```go
Note: column.Column[OrderSummaryView]{
	Name: "note", Label: L10nOrderSummaryView_Note, Kind: column.Text,
	Get:  column.Field(column.Text, func(r OrderSummaryView) any { return r.Note }),
},
```

What `Field` reads, for the field's type:

| The field's type | Read as |
|---|---|
| a pointer | nil is `Null`; otherwise what it points to, by these rules |
| a `driver.Valuer`: every pgtype type, `decimal.Decimal`, `uuid.UUID`, an app's own | its `Value()`: nil is `Null`; otherwise that value, by these rules |
| `time.Time` | itself |
| a string, `[]byte`, bool, integer or float type, named or not (`type EventID int64`) | its value |
| `[16]byte`, named or not | a UUID, in canonical text |

What each kind takes:

| Kind | Takes |
|---|---|
| Text | a string, `[]byte`, a UUID |
| Integer | an integer |
| Number | a float or an integer; a string as a numeric's exact digits, as `column.Numeric` (`decimal.Decimal` and `pgtype.Numeric` both give one) |
| Bool | a bool |
| Date, Time | a `time.Time`; `"infinity"` or `"-infinity"` as `column.Infinite` |
| Enum | nothing: enum getters stay A4's, since sqlc types a nullable enum `Null<Type>` with or without pointers |

- A type `Field` can't read, or a kind that can't take it, panics when the
  set is declared, which is when the models package is initialized: at
  the app's start, or in any test that imports it. The message names the
  kind and the type, `column: number can't read ids.Money`, and the stack
  names the set's line, which names the column.
- A `driver.Valuer` whose value its kind can't take panics on that row,
  naming both types. pgtype's types, `decimal.Decimal` and `uuid.UUID`
  never do.
- Tested in `gentest`, against PostgreSQL, with sqlc's defaults and with
  `emit_pointers_for_null_types: true` plus these overrides, each with
  `pointer: true` for its nullable entry: `numeric` to `decimal.Decimal`;
  `date`, `timestamp` and `timestamptz` to `time.Time`; `uuid` to
  `uuid.UUID`; `interval` to `time.Duration`; and a column override to an
  app's `type … int64`. With pointers but without the `date`, `timestamp`
  and `timestamptz` overrides, sqlc keeps pgtype for them, which `Field`
  reads too. sqlc v1.29.0 matches `db_type` spelled `pg_catalog.numeric`,
  `pg_catalog.interval`, `pg_catalog.timestamp`, `timestamptz`, `date` and
  `uuid`, and silently ignores `pg_catalog.timestamptz` and `timestamp`;
  the docs give the spellings the test uses.
- `interval` takes no kind, with or without an override: the set leaves it
  out and names it, as for `jsonb`.
- §7's row on `emit_pointers_for_null_types` and column overrides goes. A
  new row: an `overrides` entry on an enum column, or on an enum's type,
  gives a field that isn't `<Type>` or `Null<Type>`, so the enum getter
  doesn't compile.
- `column.UUID`, `column.Numeric` and `column.Infinite` stay.

**Sub-questions, each with a default:**

- **A5.1a.** Getters resolved at run time, as above, *default*; or genx
  parameters mirroring sqlc's options (`emit_pointers_for_null_types`,
  the overrides) for compiled getters. The default needs nothing written
  twice, and a parameter couldn't say how to read an app's own type. It
  moves the failure from compile time to the package's initialization.
- **A5.1b.** The name `column.Field`, *default*.
- **A5.1c.** `interval` stays out of every kind, *default*. The
  alternative is a `column.Duration` kind with a `Value.Dur
  time.Duration` field. ui's tables switch on `Kind`, so that would also
  need a ui amendment to render one.

#### A5.2 Text methods on enums (M2, F28)

The enums file declares two more methods per enum type:

```go
// MarshalText returns t's value, or an error when t isn't a value of
// OrderStatus.
func (t OrderStatus) MarshalText() ([]byte, error)

// UnmarshalText sets t to text, or returns an error when text isn't a
// value of OrderStatus.
func (t *OrderStatus) UnmarshalText(text []byte) error
```

- The error reads `models: "bogus" is not a value of OrderStatus`, with no
  sentinel. handlers' `ParamText` turns it into `ErrBadParam` (a 400), so
  `/events/3/status/bogus` never reaches PostgreSQL.
- A value is one of the enum's values in SQL, `""` included only when the
  enum has it. No other text passes, case included.
- handlers' URL builders call `MarshalText` through `handlers.Text`, which
  panics on an error. A builder given a value that isn't the enum's then
  panics, which is a programming error.
- `encoding/json` uses them too, so marshalling a sqlc row whose nullable
  enum is null (`NullOrderStatus{}`, whose value is `""`) fails, unless
  `""` is a value. Apps send their own API types (oapi-codegen), not sqlc
  rows. pgx doesn't use text methods.
- A new §7 row: an app's own `MarshalText` or `UnmarshalText` on an enum
  type gives `redeclared`.

#### A5.3 Registering enums with pgx (M3, F15)

A fourth generator, **`pgx`**, writes `<dir>/zz_<package>_pgx.go` when the
default schema has an enum:

```go
// Code generated from sqlc's request by github.com/epistemer/models. DO NOT EDIT.

package models

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// RegisterTypes registers every enum of the schema, and its array, with
// conn's type map, so pgx can encode and scan []OrderStatus. For
// pgxpool.Config.AfterConnect.
func RegisterTypes(ctx context.Context, conn *pgx.Conn) error {
	types, err := conn.LoadTypes(ctx, []string{
		"public.order_status", "public._order_status",
		"public.payment_method", "public._payment_method",
	})
	if err != nil {
		return err
	}
	conn.TypeMap().RegisterTypes(types)
	return nil
}
```

- Names are schema-qualified with the request's default schema, in §4.1's
  order, each enum followed by its array, which PostgreSQL names `_` plus
  the enum's name. pgx matches names as written, so no quoting is needed.
- It needs pgx v5.7.0 or later, which added `LoadTypes` and `Map.RegisterTypes`.
- An app wires it as `cfg.AfterConnect = models.RegisterTypes`.
- New refusals, made by `pgx` only: an enum whose Go type is
  `RegisterTypes`; a query whose constant hides a name the file uses
  (`context`, `pgx`, `string`, `error`, `nil`).
- A new §7 row: the array's name differs from `_<enum>` when PostgreSQL
  shortened or renamed it (an enum name of 63 bytes, or a clash). Then
  `RegisterTypes` fails on connect, naming the type.
- **A5.3a.** A new generator, *default*, so that `enums` keeps working
  on any `sql_package`; or `RegisterTypes` in the enums file, which then
  needs pgx/v5.
- **A5.3b.** The generator's name `pgx`, the file `zz_<package>_pgx.go`
  and the function `RegisterTypes(ctx context.Context, conn *pgx.Conn)
  error`, *default*.

#### A5.4 Options whose label is data (M4, F8)

Package `option` gains one function. `SelectOption` stays as it is.

```go
// Static returns an option whose label is text from data, such as an
// event's name: its Label renders text in every locale, and its K is "".
func Static(value, text string) SelectOption
```

- A data label has no key, so `Label().K()` is `""`. No ui package reads
  `K()` of an option's label.

#### A5.5 An enum value's English text is the value made readable (M5, F19)

D7 and §5.3 change: an enum value's text is `readableValue(v)`, the value
made readable as handlers' interface §13.3 makes route keys readable. The
value is split at `.`, `_` and `-`, and where lower case turns to upper
(a run of capitals stays one word, and a capital followed by a lower-case
letter starts a new one: `HTTPServer` is `HTTP Server`). Each word's first letter is
upper-cased if it is an ASCII letter, and the words are joined with
spaces. When that leaves no word, the text is the value itself, so an
empty value keeps an empty text. Keys, paths and variables don't change.

| Value | Text |
|---|---|
| `in_review` | `In Review` |
| `credit-card` | `Credit Card` |
| `bank/transfer` | `Bank/transfer` |
| `cash:on:delivery` | `Cash:on:delivery` |
| `inReview`, `userID` | `In Review`, `User ID` |
| `u2f`, `level_3` | `U2f`, `Level 3` |
| `caf§` | `Caf§` |
| `!!` | `!!` |
| `''` | `''` (empty) |

- The rule for tables, views and columns (`readable` of §5.1, split at
  `_` only) stays.
- i18n shows an unedited value's new text at once. An edited one keeps
  its edit, which records the old text as the one it was based on (i18n
  §8.1).
- It changes neozp's labels convention, which said an enum value is
  itself (decisions.md D7, 2026-11-24).

**Clarified while building it** (M7, [review 0014](reviews/0014-a5.md)), by
Claude as owner: the enums file now imports `fmt`, so `enums` refuses a
query whose constant hides a name that file uses (§6), as `views` and
`pgx` do for theirs. A `driver.Valuer` whose value is of a named basic
type, or a `[16]byte` for Text, is read by the same rules as a field of
that type. A field that is a pointer to an interface is refused when the
set is declared. `pgx` needs pgx v5.7.0 or later, which added `LoadTypes`
and `Map.RegisterTypes`: v0.5.0's docs said v5.6.0, which has neither
(corrected after the tag, from pgx's changelog). Each refuses only apps whose generated code couldn't
compile or would panic later.

### A6. A listing that skips its total (2026-12-02, for v0.6.0)

> **Decided by epistemer on 2026-12-02** (neozp
> [D13](https://github.com/epistemer/neozp/blob/main/docs/decisions.md), the
> default of the board's "models: a listing option to skip the total"). From
> review 0031 of ui/remote (ui v0.7.0): a remote select lists
> `SuggestionLimit+1` rows and never reads the total, but a full page makes
> `List<Type>` run `SELECT count(*)` on every search keystroke.

`listing.Query` gains one field:

```go
NoTotal bool // don't count the rows that match; List<Type> returns a total of -1
```

- The zero value keeps today's behaviour, so nothing existing changes.
- With `NoTotal`, `List<Type>` runs the rows statement only and, on
  success, returns `-1` as the total, even when the rows would have told it
  (a short last page). A caller that sets `NoTotal` has said it won't read
  the total, and `-1` makes a read of it visible in a test on a small
  fixture, where a short page would have hidden it. An error returns `0`, as
  before.
- `listing.Build` ignores `NoTotal` and still returns both statements: the
  generated code decides not to run the count. So code generated before A6
  keeps working with a newer `listing` package, running the count it always
  ran, and a hand-written caller of `Build` is unaffected.
- `NoTotal` is not an `ErrQuery`: it changes no check. A negative `Limit` or
  `Offset`, an unknown column and the other refusals still return `ErrQuery`.
- A table package passes it through its `ListingQuery()`. ui's `ui/remote`
  sets it (ui's own change, in its next amendment); a table that shows a
  count doesn't.
- The generated code's doc comment says the total is `-1` for such a query.

### A7. Migrations and seeds (2026-12-11, for v0.7.0)

Locked by epistemer on 2026-12-11 with the defaults of M1–M8; the design
is [ADR 0009](adr/0009-migrations-and-seeds.md) (neozp D17, which
supersedes D12 R3's line on migrations). A nested module,
`github.com/epistemer/models/migrate`, with `migratetest` (§4.8, §4.9), the
layout of an app's migrations (§2) and five limits (§7). It changes
nothing for an app that doesn't import it: a minor version, `v0.7.0`, and
the module's first tag, `migrate/v0.7.0`.

Changed after the lock, while building M9.2, by Claude as owner. Each
changes no call's signature, and each can be overturned:

- **The runner steps** one migration at a time and checks the context
  before each, instead of golang-migrate's `GracefulStop`, which races with
  itself under the race detector. The contract for a cancelled context is
  unchanged.
- **The runner's own lock** covers a whole `Up`, `To` or `Seed`, with the
  state checks under it. Without it, a second replica that started during
  a migration read the database as dirty and failed (a test of two
  replicas showed it). So waiting for another runner follows the context,
  not golang-migrate's 15 s.
- **The pool needs two connections**: `Up`, `To` and `Seed` each take one
  for the lock, besides the one `New` holds.
- **`To` refuses a version that isn't in the files**, before anything runs.

The choices as locked:

| | Choice | Locked | Alternative |
|---|---|---|---|
| M1 | How `New` reaches the database | The app's `*pgxpool.Pool`, as Confab's store holds | A getter interface for a URL, as cfgx libraries take settings (models would open its own connection, and see the URL) |
| M2 | The seeds' table | `schema_seeds`, next to golang-migrate's `schema_migrations` | `models_seeds` |
| M3 | A seed's shape | A struct, `Seed{Name, Run}` | An interface, `Name()` and `Seed(ctx, tx)`, for seeds that carry state |
| M4 | Seeding a database that isn't current | Refused (`ErrNotCurrent`) | Allowed |
| M5 | How tests find the server | A `url` argument; skipped when `""` | A fixed environment variable that `migratetest` reads |
| M6 | `To(ctx, 0)` outside tests | Allowed, as golang-migrate allows it | Refused |
| M7 | What undoing does to the seeds' record | `To(ctx, 0)` empties it; a partial `To` keeps it | Record each seed's version and forget those above the target, which risks duplicate rows when a seed's tables survived |
| M8 | Test isolation | A database per test (needs CREATEDB) | A schema per test, with `public` on the `search_path` and extensions created `WITH SCHEMA public` |

### A8. Seeds that call the app's functions (2026-12-11, for migrate/v0.8.0)

Decided by epistemer on 2026-12-11 when locking A7 (neozp D18): a seed may
be a Go step that calls the app's own functions, not only SQL, so seed data
passes the app's rules. models still imports none of auth, access or
messages. The shape is Claude's, as owner, under neozp D19 (an additive
change is the package's call), and epistemer can overturn it:

- **`Seed.Ended func(ctx, committed bool)`**, optional. `Seed` calls it
  once the seed's transaction has ended, before the next seed begins, and
  never for a seed it skipped. An app whose transaction type runs hooks
  after a commit wraps the `pgx.Tx` in `Run` and runs the hooks in
  `Ended` (§4.8).
- **ADR 0009 D5 changes**: seeds are no longer "SQL only". Reference data
  that must pass the app's rules, such as a shop's first products, may be
  a seed; plain reference data still belongs in an
  up-migration.
- A failed commit's error now names the seed, as a failing `Run`'s does.

It adds a field and changes no call's meaning: a seed without `Ended` runs
as before. A minor version of the nested module, `migrate/v0.8.0`; the root
module is unchanged.

The alternatives, open to epistemer: a `Run` that takes an interface with
`OnCommit`, a second field beside `Run` with models keeping the hooks; or a
generic `Step[T]` that wraps the `pgx.Tx` in the app's type, which is more
API for the same result.

### A9. Counters per subject and period (2026-12-11, for counter/v0.1.0)

Decided by Claude as owner on 2026-12-11 under neozp D19, which makes an
additive change the package's call; epistemer can overturn any of it. It
answers [neozp#26](https://github.com/epistemer/neozp/issues/26). The
design is [ADR 0010](adr/0010-counters-per-period.md), the interface §4.10.
A new nested module, `github.com/epistemer/models/counter`: nothing changes
for an app that doesn't import it, and models' root module is unchanged.

| | Choice | Taken | Alternative |
|---|---|---|---|
| C1 | Where it lives | A nested module of models (epistemer's pick, 2026-12-11) | A repository of its own, `epistemer/counters` |
| C2 | The amount | `shopspring/decimal`, stored as `numeric` | `pgtype.Numeric`; int64 minor units |
| C3 | Ids | Text | bigint |
| C4 | Shape | Package functions over a `pgx.Tx` | A `New` with options |
| C5 | The lock | A helper, `Lock`, plus guidance | Guidance only |
| C6 | Periods | Day and month, by `Span` and `Calendar` | Weeks and rolling windows now |
| C7 | The table | `counters` | `counter_values` |

### A10. Column sets for reports (2026-12-22, for v0.8.0)

> **Approved by epistemer on 2026-12-22, additive.** The design is
> [ADR 0011](adr/0011-column-sets-for-reports.md). §0, §2, §4, §4.3, §5, §6
> and §7 state it.

A `:many` query whose name ends in `Report` gets `<Query>Columns` in the
views file, the same shape as a view's column set, and labels as if it were
a relation named after it in snake case. It gets no listing. There is no
new parameter. An app with no such query gets the same bytes as before.

**Upgrading an app that already has such a query.** What was a plain query
becomes a report the next time genx runs:

- `labels` writes a title and a label per column for it, so i18n declares
  `L10n<T>…` variables, and the app's translators see new keys. This happens
  whether or not the app uses `views`.
- With `views`, the views file declares `<Query>Columns`. An app that had no
  views file gets one.
- With `views`, a query that §6 refuses **stops a run that worked before**:
  most likely one that returns a single column, has an unnamed or repeated
  column, uses `sqlc.embed`, or shares its name with a table or view (the
  query `FeesReport` over a view `fees_report`). genx then writes none of
  models' files, and the message names the query and what to change. A name that doesn't end in
  `Report` always works, and costs one rename in Go.
- A build can also break after a run that passes: the app declares the same
  `<Query>Columns` in its models package, uses `views` without `labels` or
  `enums`, or the query selects a column whose override `column.Field` can't
  read, which panics when the package is initialized (§7).

Decided while building it, by Claude as owner; each can be overturned:

- **The refusals are `views`' own.** §4's shared checks would stop an app
  that uses only `labels` and `enums` for a query it never asked to be a
  report. So `labels` leaves out the labels of a report `views` refuses.
- **The query's comment isn't its title** (§5.3).
- **The row's type is refused when only sqlc's Go options decide it** (§6).

Two gaps in A4 and A5 came up and are closed, each for views and reports,
and each only for an app whose generated code didn't compile: a query named
`Any` hid the `any` of A5's getters, and an enum constant could already have
a column set's name.

### A11. Columns of rows that no view has (2026-12-22, for v0.8.0)

Decided by epistemer on 2026-12-23, on whether it belongs here or in ui's
`tables` (O1): "Keep it in models".

A view's columns are generated. Some tables show rows that no table keeps: the
steps a price was worked out by, two versions compared, what a supplier
answered to an import. Until now each of their columns was a `Column` literal
of five lines, whose kind was written twice (in `Kind` and in `Field`).

```go
var step = column.Of(l10nStep, func(s Step) string { return s.Name })
```

| | Choice | Taken | Alternative |
|---|---|---|---|
| O1 | Where it lives | `column`, so that every table package reads it like a generated one | ui's `tables` |
| O2 | The name | The label's key, so nothing is written twice | A second argument |
| O3 | The kind | From the type that `get` returns, read as Go stores it: a `driver.Valuer` says how a value goes to a database, and these rows go to none | An argument; or a `Valuer`'s own answer, which can be null, fail or be of another kind row by row |
| O4 | A zero `time.Time` | Null: Go rows have no other way to say "never" | The year 1 |
| O5 | Searching and sorting such rows | Not here: a table over them shows them all (ui's `TableView.Rows`). Rows to search are a view's | A listing over a slice |
| O6 | Rows that the database holds | Never by `Of`: they get a view, and its generated columns | |

**What the database holds gets a view (O6)**, however few the rows are and
however the program came by them. The lines of an order that a page already
loaded are rows of a table, so this is wrong:

```go
var qty = column.Of(l10nQty, func(l models.OrderLine) int32 { return l.Qty }) // no: write order_line_view
```

`order_line_view` gives the same column, `models.OrderLineViewColumns.Qty`, with
its label and kind from the schema, and the page can search, sort and filter it.
The steps that the order's price was worked out by are in no table: they are
what `Of` is for.

### A12. Columns that hold several values (2026-12-22, for v0.8.0)

Decided by epistemer on 2026-12-23: he took the filter ("The feature is
welcomed"), and that two `column.Value`s no longer compare with `==`
("Accept it").

A list page often keeps the rows that have some other record: the orders with
this product, the customers with a paid order. A view can hold those records
as an array (`ARRAY(SELECT …)::bigint[]`), but its column was left out of the
set, and `listing` had no way to ask what an array holds, so such a filter
needed a query of its own.

- **`column.Many`**: the kind of an array of text, integers or an enum.
  `Column.Elem` is the kind of its values, and `Value.Many` holds them.
- **`column.Each`** reads one, for generated sets (§4.6).
- **`listing.Has`**: the rows whose array holds a value (§4.4).
- **`views`** writes a column for such an array, of a view or of a report
  (A10), where it left it out.

```go
c := models.CustomerListViewColumns
listing.Filter{Column: c.Statuses.Name, Op: listing.Has, Value: models.OrderStatusPaid}
```

| | Choice | Taken | Alternative |
|---|---|---|---|
| N1 | How a column says so | One kind, `Many`, and `Elem` for the values' | A kind for each array, or a flag beside `Kind` that every reader of `Kind` would have to know |
| N2 | Which arrays | Of text, integers and enums, in one dimension: what a page filters on | `uuid` and the other kinds, which can come later |
| N3 | A null inside | Left out: it matches no filter | A null `Value` in `Many` |
| N4 | An empty array and a null one | Told apart by `Null`; neither matches a filter | Both null |
| N5 | The SQL | `$n = ANY("col")`, whose value has the type of the array's | `"col" @> ARRAY[$n]`, which a GIN index can serve, but needs the type written out. An array that a view works out has no index either way |
| N6 | Several values at once | Not here: `Has` takes one, as `Eq` does, and two filters ask for both | "Any of" these, with a slice |

**What it changes for an app.** Generated sets gain a field for each such
array. `column.Value` holds a slice, so Go no longer compares two with `==`:
compare the field of their kind, or use `reflect.DeepEqual` in a test.

### A13. A record of every migration run (2026-12-26, for migrate/v0.9.0)

An app found the fault. epistemer decided on 2026-12-26 that every run is
kept ("it should store all the runs instead of a single row") and locked the
options of `Up`. The rest is Claude's, as owner.

golang-migrate keeps one number for a database, the newest version that it
ran. A file that comes later with a smaller number is never run. `Up` returned
no error, `Status` counted the database as current, and the program started
without a table. It happens when branches that each add a migration are joined
in another order than their numbers, on a database that lived through it.

- **`Runs(ctx)`** lists every run, the newest first, each a `Run`: the version,
  its name, a `Direction`, when it started and finished, and why it failed. No
  run is ever deleted. They are in `schema_migrations_run`.
- **`ErrSkipped`**, from `Up` and `To`, names the files that never ran.
- **`Up(ctx, AskSkipped(os.Stdin, os.Stdout))`** asks whether to run them now,
  and **`Up(ctx, RunSkipped())`** runs them without asking.
- **`Status.Skipped`** counts them, and `Current()` is false with any.
- **`Force(v)`** says that the database has every file up to `v`, so it is the
  way out here too.

golang-migrate's own table stays beneath, because the library needs its number.

| | Choice | Taken | Alternative |
|---|---|---|---|
| R1 | What a skipped file does (locked) | Stops `Up`, unless an option has it run | Run it always: it was written for the schema of its number, and nobody tested it on a later one |
| R2 | When a run is recorded | Before its file, and finished after it | After it: a runner that dies in between leaves no trace |
| R3 | What says that a version is there | Its newest run, and not a later `Force` below it. When that run never finished, or failed, golang-migrate's number: a clean database at that version has it, and one below hasn't | The rows alone: they would refuse a whole database whose runner died just after a file |
| R4 | A database from before the record | Every file up to its number is `assumed`, once | Refuse it until somebody says so |
| R5 | One that is newer than the files | Left alone: the program whose files it ran makes the record | Record what these files know, and refuse the newer program later |
| R6 | How `Status` tells | A count, so that two of them still compare with `==`; the error has the names | A list of versions |
| R7 | A file that was edited after it ran | Not told | A sum of each file's text in the record, which would refuse a database over a comment |
| R8 | The options on `To` | None: it refuses, and `Up` settles the database first | The same options: a file run late only to be undone, or one above `version` whose down file has nothing to undo |
| R9 | golang-migrate's number while a file runs late | Not touched, not even marked dirty | Marked dirty at the newer version: the only ways on, `Force` at it or below, would count the late file as run or run the newer files twice |
| R10 | What a late file that fails leaves | Its run with the error, and a clean database that still lacks it: nothing after it ran, and the next `Up` stops or asks again, with the error | `ErrDirty`, by R9's reason |
| R11 | Who counts as somebody to ask | A terminal, or a reader that is no file, which the program chose. An end of input is no answer, so it is a no | An empty line from anything: a server's input could say yes |
| R12 | While the question is open | The Migrator's lock is held, so other runners wait, and then find the work done | Ask first and lock after: two people are asked, and the answer may be to an old question |
| R13 | What `Error` holds | PostgreSQL's message, code and line | golang-migrate's whole error, which has the file's text and a row's values, in a table that is never emptied |

**What it changes for an app.** Nothing, on a database that ran every file. A
check of its own that lists every table meets one more. `Up` takes options, so
an interface of the app's own with `Up(context.Context) error` no longer fits a
`*Migrator`.

**A limit.** `To` undoes files in the order of their numbers, also those that
ran late.

### A14. Filters that know whose rows they keep (2026-12-25, for v0.9.0)

Additive, and decided for epistemer: an app's list pages asked for it.

A program that narrows a listing wrote its filter as text:
`listing.Filter{Column: c.State.Name, Op: listing.Eq, Value: "paid"}`. The name
came from a generated column, but as a string: another view's column compiled,
and the listing failed when somebody opened the page, or worked by luck where
both views have the name. So did a value of another kind.

- **`Is`, `Not`, `From`, `To`, `Before` and `Has`** on `Column[R]` make a
  `column.Only[R]`: the filter, with the row type of its view.
- **`column.Where`** narrows a generated listing method by them. The method's
  rows and the columns' must be the same type, or it doesn't compile.
- A table package takes `Only[R]` where it wants a question about its own rows,
  such as a link that opens a table with a filter set.

```go
c := models.OrderListViewColumns
paid := column.Where(q.ListOrderListView, c.Status.Is(models.OrderStatusPaid), c.PlacedAt.From(monday))
rows, total, err := paid(ctx, listing.Query{Limit: 20})
```

| | Choice | Taken | Alternative |
|---|---|---|---|
| W1 | Where it lives | `column`, which imports `listing`: a table package needs the plain value too | `listing`, which would have to import `column` for it |
| W2 | A value of the wrong kind | Panics where it is asked, as `Field` and `Of` do | A column that knows its Go type, `Column[R, T]`: it would change every generated set and everything that takes a column |
| W3 | A value that a person typed | Not for these: a table package reads it by the column's kind | An error from each method, which every declaration would have to handle |
| W4 | How a listing takes them | `Where` around the method, which stays as it is | A second parameter of every `List<Type>`, which is not additive |
| W5 | Which questions | Those that apps ask. `>` stays in `listing.Filter` | One method for each `Op` |
| W6 | `listing.Filter` | Stays, and `Only.Filter()` gives it | Deprecate it, which a table package's own state still needs |

**What it changes for an app.** Nothing until it uses them. `column` imports
`listing` now, which imports only the standard library.

### A15. Names of tables, and partitions (2026-12-26, for v0.10.0 and partition/v0.1.0)

> **Locked by epistemer on 2026-12-26** ("Yes, lock it"), choice by choice
> ([partition.md §11](partition.md#11-decided-by-epistemer-2026-12-26)). §4.11 to §4.14 state it.

Additive. An app that doesn't name `tables` in its genx.yaml gets the same bytes
as before, and the root module requires nothing new.

- **`tables`**, a fifth generator, and the package `table`: "A generator of its own", and not a part of `views`.
- **`partition`, `partitiontest` and `partitionschema`:** the first half of the design, making and closing partitions.

Added by what building it showed, and **locked by epistemer on 2026-12-27** ("Lock them"):

- **`MakeSince`,** the setting **`quiet_zone`,** and in SQL **`partition_index_drop`, `partition_trigger_drop` and
  `partition_forget`.**
- **`Declare` takes the table alone.** The rule of when a partition may leave (`MayLeave`) comes with leaving. The
  upgrade then doesn't compile until an app has said it for each table, which is meant.
- **`lock_wait` is the pause between two tries** for a lock, and not how long one is waited for.

Decided while building it, by Claude as owner; each can be overturned:

- **The variable is sqlc's type and `Table`,** as `<Type>Columns` is, and not the label's name, which loses
  `table_prefix`.
- **`WithClock`, `WithLogger` and `SchemaDown`,** which the design didn't have.
- **`AtMost` counts locks,** so a query that names only a column of `partition_follow` fails it: PostgreSQL reads one
  partition for it and locks them all.
