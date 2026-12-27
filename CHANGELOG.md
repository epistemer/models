# Changelog

## v0.10.1 (2026-12-27)

- **The generators keep up with a large schema.** `tables` needed more than the
  30 seconds that genx gives a generator for 500 tables, and `views` ten; each takes
  less than one now. What they write is the same, byte for byte.

## partition/v0.1.0 and partition/partitionschema/v0.1.0 (2026-12-27)

Large tables split by date: amendment A15, locked by epistemer on 2026-12-26.
They need models v0.10.0.

- **The nested module `partition`** makes the partitions of a table ahead of time and closes
  old ones: `partition.Schema` for a migration, `Declare`, `New` and `Work`, and `partition_view` for a page. Partitions
  don't leave the database yet.
- **`partition/partitiontest`:** `Check` takes a table through its life, and `AtMost` fails a query that would search
  every partition.
- **The nested module `partition/partitionschema`** declares the settings for a
  cfgx app.

## v0.10.0 (2026-12-27)

Names of tables: the first part of amendment A15, locked by epistemer on
2026-12-26.

- **The generator `tables`** writes a typed name for every table and view,
  `models.OrderTable`, in the new package `table`. Add it to `generators:` in genx.yaml; nothing
  changes without it.

## v0.9.0 (2026-12-27)

A filter that a program writes.

- **A column says what is asked of it** (amendment A14): `Is`, `Not`, `From`,
  `To`, `Before` and `Has` on every generated column, and `column.Where`, which
  narrows a listing method by them. A filter on another view's column no longer
  compiles, and a value of the wrong kind panics where it is written.
- **When you upgrade:** nothing to do. `listing.Filter` stays as it is, for a
  table package and for a query that a program builds from names.

## migrate/v0.9.0 (2026-12-27)

A record of every run.

- **Every run is kept** (amendment A13), in `schema_migrations_run`, and never
  deleted. `Migrator.Runs` lists them, the newest first: up, late, down, forced
  or assumed, when each started and finished, and why it failed.
- **A skipped migration stops the start.** golang-migrate keeps one number for a
  database, so a file that came later with a smaller number was never run, `Up`
  returned no error and `Current()` was true. `Up` and `To` now refuse a
  database that lacks one with `ErrSkipped`, which names the files;
  `Status.Skipped` counts them.
- **`Up` takes options for such a database:** `AskSkipped(os.Stdin, os.Stdout)`
  asks at the terminal whether to run the files now, and `RunSkipped()` runs
  them without asking.
- **`Force(v)` records every file up to `v` as run:** the way out when their
  changes were made by hand.
- **When you upgrade:** nothing to do for a database: the first `Up` records
  every file up to its number as assumed. `Status` takes a second connection
  from the pool. An interface of your own with `Up(context.Context) error` no
  longer fits a `*Migrator`: add `...migrate.UpOption`.

## v0.8.0 (2026-12-23)

Columns for reports, for arrays and for a program's own rows: amendments A10
(ADR 0011), A11 and A12, approved by epistemer on 2026-12-22 and 2026-12-23.

**When you upgrade:** run `go tool genx`, since every views file with a listing
changes, and replace any `==` between two `column.Value`s.

### Reports (A10)

- **Column sets for reports.** `views` writes `<Query>Columns` for every
  `:many` query whose name ends in `Report`: the set a view gets, over the
  row type sqlc generates for the query. No listing, filter or sort: a report
  runs its own query. `labels` writes a title and a label per column, as for a
  view named after the query in snake case: `table.revenue_report`,
  `L10nRevenueReport_Fees`.
- **An app that already has such a query** gets the new labels and, with
  `views`, the new set. **It can stop a run that worked:** `views` refuses a
  report it can't match (one column, an unnamed or repeated column,
  `sqlc.embed`, the name of a table or view; interface §6). The message says
  what to change; a name that doesn't end in `Report` always works. A
  hand-written `<Query>Columns` in the models package is now `redeclared`:
  delete it. Interface §11, A10 has the whole list.
- **Cast what a report computes.** Without a `database:` in its config, sqlc
  types `sum` as `bigint` and `max` as nothing: write `sum(fee)::numeric`.

### Added

- **`column.Of`** declares a column of rows that no view has, in one line: the
  label's key is its name, and what the function returns gives its kind
  (amendment A11). It is for rows that no table holds: what the database holds
  gets a view.
- **Columns that hold several values** (amendment A12). An array of text,
  integers or an enum in a `_view` or a report gets a column of the new kind
  `column.Many`, whose values' kind is `Column.Elem`; it was left out. Its
  getter is `column.Each`, and its values are in `Value.Many`.
- **`listing.Has`** keeps the rows whose array column holds a value.

### Changed

- `column.Value` holds a slice now, so two values no longer compare with
  `==`. Compare the field of their kind, or use `reflect.DeepEqual`.

### Fixed

- A listing method called with a nil `listing.Source` panics with a message that
  names the method. It was a memory fault, which on Windows ended the program
  on some new processors, with no panic to recover from.
  **Every views file with a listing changes: run `go tool genx`.** `views` now
  refuses a query named `Panic` there, whose constant would hide the function.
- `views` refuses a query named `True` when it writes a file: its constant hid
  the `true` of every getter of an enum that may be null (since v0.4.0), so the
  file didn't compile.
- `views` refuses a query named `Any` when it writes a file: its constant
  hid the `any` of every getter (since v0.5.0), so the file didn't compile.
- `views` refuses a view whose column set has the name of an enum's constant,
  which didn't compile either (since v0.4.0).

## migrate/v0.8.1 (2026-12-14)

### Fixed

- **A seed's commit can't be cancelled.** A context cancelled once `Run`
  had returned aborted the commit midway, so `Seed` reported a failure and
  `Ended(false)` for a seed the server may have committed, and the success
  hook never ran. The commit now runs on a context that can't be cancelled;
  if it still fails (a dropped connection), `Seed` asks the database whether
  the seed is recorded and tells `Ended` the truth. When even that can't be
  told, `Ended` isn't called and the error says the outcome is unknown.
  Found by the cross-model review of 2026-12-14.

## counter/v0.1.0 (2026-12-14)

Amendment A9 (ADR 0010, neozp#26). Nothing changes for an app that doesn't
import the new module.

- **The nested module `github.com/epistemer/models/counter`**, on pgx
  v5.9.2 and shopspring/decimal v1.4.0: a count and a sum per subject, name
  and period, in the app's PostgreSQL transaction.
  - `Schema`, the table `counters`, for the app's migrations.
  - `Get`, `Add` and `Lock` over a `pgx.Tx`. `Lock` makes a check against
    a limit safe when events arrive together.
  - `Span` (`Day`, `Month`), `Period`, `ParsePeriod` and `Calendar`.
  - Errors: `ErrKey`, `ErrSpan` and `ErrPeriod`.
  - `Lock`'s order is documented: by subject, name and then the period's
    text, so a month before its days. A transaction that adds to several
    counters without `Lock` adds in that order, or it can deadlock against
    a `Lock` (cross-model review of 2026-12-14).

## migrate/v0.8.0 (2026-12-11)

Amendment A8 (neozp D18 and D19). The root module is unchanged.

- **`migrate.Seed.Ended`**, optional: called once a seed's transaction has
  committed (`true`) or rolled back (`false`), before the next seed, and
  never for a seed already recorded. A seed can now call the app's own
  functions over its `pgx.Tx`, and the app's after-commit hooks run in
  `Ended`.
- A failed commit's error now names the seed.

## v0.7.0 and migrate/v0.7.0 (2026-12-11)

Amendment A7, locked by epistemer on 2026-12-11 with the defaults of M1–M8
(ADR 0009, neozp D17). Nothing changes for an app that doesn't import the
new module.

- **The nested module `github.com/epistemer/models/migrate`**, on
  golang-migrate v4.20.1 and pgx v5.9.2:
  - `migrate.New(ctx, pool, migrations)`, with `Up`, `To`, `Force` and
    `Status`, runs the app's golang-migrate files. The same directory is
    sqlc's schema.
  - `Seed` runs each `migrate.Seed{Name, Run}` once per database, in its
    own transaction, recorded in `schema_seeds` under an advisory lock.
  - Errors: `ErrDirty`, `ErrAhead` and `ErrNotCurrent`.
  - A cancelled context stops after the migration in progress.
- **`migrate/migratetest`**:
  - `Pool`, a database per test with every migration applied;
  - `RoundTrip`: up, down and up again, failing on anything the downs
    leave behind;
  - `Fixtures`, which loads SQL rows.
- **The root module is unchanged:** golang-migrate stays in the nested
  module.
- **The shop fixture and the example** keep their schemas as migrations.
  The requests change only in `settings.schema`.

## v0.6.0 (2026-12-02)

Amendment A6, decided by epistemer on 2026-12-02 (neozp D13).

- **`listing.Query.NoTotal`.** A query that doesn't read the total sets it:
  `List<Type>` then runs no `SELECT count(*)` and returns a total of `-1`.
  The zero value keeps today's behaviour. `listing.Build` ignores it and
  still returns both statements, so code generated before this release works
  with the new `listing` package. The generated views files change in their
  doc comment and one early return; regenerate with `go tool genx`.

## v0.5.1 (2026-11-24)

Fixes from review 0015 of A5.

- `column.Field` reads a `[16]` array of a named byte type (it panicked),
  and a panic on a Valuer's value names the value's own type.
- Docs: `pgx` needs pgx v5.7.0 or later, not v5.6.0; sqlc's `db_type`
  spellings in interface §4.3; wording in §0, §2, §3, §4 and A5.5.

## v0.5.0 (2026-11-24)

Confab iteration 1's findings, amendment A5 (ADR 0008), locked by
epistemer on 2026-11-24.

- **Column sets read any field type sqlc generates** (A5.1, F5): with
  `emit_pointers_for_null_types: true` and `overrides` (`decimal.Decimal`,
  `time.Time`, `uuid.UUID`, `time.Duration`, an app's own types), each
  with a pointer when nullable. New `column.Field`, which every generated
  getter but an enum's calls; it learns the field's type when the set is
  declared and panics there if its kind can't read it.
- **Text methods on enums** (A5.2, F28): `MarshalText` and
  `UnmarshalText`, which refuse a value the enum doesn't have.
- **A fourth generator, `pgx`** (A5.3, F15): `zz_<package>_pgx.go` with
  `RegisterTypes(ctx, conn)`, registering every enum and its array, for
  `pgxpool.Config.AfterConnect`. Needs pgx v5.7.0 or later.
- **`option.Static(value, text)`** (A5.4, F8), for options whose label is
  data; its label's `K()` is `""`.
- **Enum values' English text is the value made readable** (A5.5, F19):
  `in_review` is "In Review", as handlers makes route keys readable. Keys
  don't change; i18n shows the new text wherever nobody edited it.
- Docs: `table_prefix`'s trade-off, that sqlc keeps the prefix in its Go
  names (F2).

**Breaking:**

- Enum values' English text changes for every app (A5.5).
- An app's own `MarshalText`, `UnmarshalText` or `RegisterTypes` in the
  models package clashes with the generated ones.
- `encoding/json` now goes through the text methods: a sqlc row whose
  nullable enum is null (value `""`) no longer marshals, unless `""` is a
  value of the enum.
- A column set whose field type `column.Field` can't read now panics at
  package initialization; under A4 the same set didn't compile.

## v0.4.0 (2026-11-22)

Column sets for views, amendment A4 (ADR 0007), for ui's tables.

- **Package `column`**: `Kind`, `Value`, `Column[R]`, and `UUID`,
  `Numeric` and `Infinite` for generated getters. A column
  holds what the schema knows: its SQL name, its label, a kind from its SQL
  type, an enum's options, and a getter returning a plain value with nulls
  unwrapped, so a table package never imports the driver.
- **`views`** also writes a `<Type>Columns` set beside each `List<Type>`.
  A column of a type no kind takes (an array, json, bytea, …) is left out
  and named in the set's comment. A numeric keeps its exact digits; an
  infinite date or time is marked.
- Two refusals: a query whose constant hides `column`, and a column set
  whose name is already a query's, a relation's or an enum's.

**Breaking:**

- `views` now needs `labels` and i18n's `labels`, and `enums` when a view
  has an enum column; on its own it worked before. Without them the views
  file doesn't compile.
- A package-level `<Type>Columns` of the app's own, for a view's type,
  clashes with the generated one.

## v0.3.0 (2026-11-16)

Interfaces for UI packages, amendment A3 (ADR 0006): what a table or form
package needs from the models is an interface models owns.

- **Package `option`**: `SelectOption` (`Value() string`,
  `Label() i18n.TKer`). The models module now requires i18n `v0.2.0` or
  later.
- **`enums`** also writes `Value()` and `All<Type>Options() []option.SelectOption`
  for every enum type, so every enum value is a `SelectOption`.
- **`listing.Source`**: `List<Type>` takes a `Source` instead of a `Query`.
  `Query` implements `Source`, so calls that pass a `Query` don't change; a
  table package can pass its own type.
- **`listing.Labeler`**: the text of the id a link column is filtered by.
  Apps implement it; nothing generates it yet.
- A refusal: an enum whose `All<Type>Options` is another enum's Go type.

**Breaking:**

- `List<Type>`'s parameter type changes, so an interface, mock or fake
  written against `List<Type>(ctx, listing.Query)`, or a variable of that
  function type, must change to `listing.Source`. Calls that pass a
  `listing.Query` don't.
- An app's own method `Value` on an enum type, or its own package-level
  `All<Type>Options`, now clashes with the generated one. An enum type can't
  be a `driver.Valuer` either.

## v0.2.0 (2026-11-16)

Listings of views, interface amendment A2 (ADR 0005). Nothing changes for an
app that doesn't switch `views` on.

- **`views`**: a `List<Type>(ctx, listing.Query) ([]<Type>, int64, error)`
  method on sqlc's `Queries` for every relation whose name ends in `_view`,
  and a `Listings` interface of them all. pgx/v5 and PostgreSQL only.
- **Package `listing`**: `Query` (search, filters, sort, limit, offset),
  `Filter`, `Op`, `Sort`, `Build` and `ErrQuery`. Every column is checked
  against the view's own; identifiers are quoted; the search is a
  parenthesized, escaped `ILIKE`. The count runs only when the page can't
  tell the total.
- **Refusals** for what would make the views file fail to compile (§6),
  and the limits (§7).
- `examples/shop` lists a view; the generated methods are tested against
  PostgreSQL in CI.

Checked on a large schema: every view gets its method, with its columns in
the view's order (ADR 0004).

## v0.1.0 (2026-11-14)

The first release, against the interface locked on 2026-11-14.

- **`labels`**: a `labels/v1` file with a label for every enum value, table,
  view and column of sqlc's default schema: permanent keys, SQL names as paths,
  `L10n` variables, and the SQL comment or the readable name as English
  text.
- **`enums`**: `Label() i18n.TKer` on every enum type sqlc declares.
- **Parameters** `dir`, `package` and `table_prefix` (genx `v0.2.0`'s
  amendment A4).
- **Refusals** for everything that would give a key two meanings or a
  variable that can't compile (interface §6, with amendment A1: two enums
  with one Go type).
- `examples/shop`; the generators' tests in the nested module `gentest`;
  sqlc fixtures regenerated in CI on three OSes.

Checked on a large schema: every key and variable comes out as expected
(ADR 0004).

Requires genx `v0.2.0` or later, i18n `v0.2.0` or later, and sqlc requests
of `v1.29.0`'s shape.
