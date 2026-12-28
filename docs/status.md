# Status log

Newest first. Every working session adds an entry: what landed, the decisions
taken for you, what's next, and what's waiting on you.

## 2026-12-27: `tables` gave up on a schema of a few hundred tables

- **Found by the first large app that added `tables`:** genx ended it after 30 seconds, so
  nothing was written. `views` was on its way there: ten seconds for 200 views.
- **How it got in:** whether a name is taken was asked for each table by walking every
  name of the schema, and working out each table's singular again on the way: 500
  tables are 250,000 singulars. `views` had asked the same way since v0.2.0, for its views
  alone, and `tables` took the check over for every relation there is.
- **Why nothing caught it:** every fixture has a handful of tables, and no test looked at how
  long a generator takes.
- **Now:** the names are gathered once, and looked up. `TestLargeSchema` runs every generator on 500
  tables, 1,600 queries and 160 enums, and fails at half of genx's limit. On the code of
  before it fails.
- **Next:** a look by another model, then the tag `v0.10.1`.

## 2026-12-27: a filter keeps what it was asked with (A14, from its review)

- **Found by the review of A14 (#39),** each proved with a failing test, then
  fixed:
  - `Where` read the caller's slice each time its listing ran, so a program that
    used the slice again changed a listing that it had already narrowed;
  - an `Only` made with a pointer or with bytes read them when its listing ran,
    while `Only.Value()` said what they were when it was asked;
  - a value whose pointer alone is a `driver.Valuer` went to the driver without
    the method, so rows were compared with the number underneath.
- **How they got in:** the value was read twice, once for `Value()` and once by
  the driver, and only the first reading was looked at. `Field`, where the
  reader comes from, reads a row there and then, so it never had to keep one.
- **Why nothing caught them:** the test for a pointer asserted that the filter
  held that very pointer. No test changed a variable after asking, and the types
  whose pointer writes them were tested with `Field` alone.
- **Now:** `Only` makes its own copy first, and both readings are of that copy.
  `TestOnlyKeepsWhatItWasGiven`, and a value written by its pointer against
  PostgreSQL.
- **Also from the review:** nil bytes, text that isn't a number, an integer over
  an `int64`'s, an enum column with no options and a zero `Only` panic where
  they are asked; an option whose value isn't its own text is written as its
  value; a listing by hand that takes a nil `Source` can't lose its filters.
- **Next:** a second look, then the tag `v0.9.0`.

## 2026-12-26: partition, a design for big tables and old months

- **Asked by you:** efficient partitioning and archiving, how much of it can be
  admin settings, and which package should do it.
- **Landed:** [partition.md](partition.md), a design and no code: a nested module
  `models/partition` for a table that is split by date, with a group of settings
  for each table, and an old month that leaves only once its file was read back.
- **Found by measuring:** splitting a table doesn't make it faster until it is very
  large, and makes a wide one slower. Splitting a table later takes a quarter of a
  second when its rows are found by a bigint id, so nothing needs splitting early.
- **Locked by you the same day,** choice by choice (§11), with "A generator of its own" for the names of
  tables: "Yes, lock it".
- **Built, the first half:** the generator `tables`, and `partition` with `partitiontest` and `partitionschema`:
  making partitions, closing them, and the test for queries that search them all. `examples/shop` has a table split that
  way. What the design had missed is in amendment A15: old rows need `MakeSince`, and the quiet hours a time zone.
- **Found while building:** PostgreSQL locks every partition for a query that names only the column which follows the
  key, though it reads one. The design said that such a query skips them. `AtMost` counts locks, so it fails there.
- **Fixed the same day,** found by trying it on a large set of tables: a trigger that forbids `truncate` wasn't on new
  partitions; `AtMost` missed what runs at commit; making a partition could hold up, and even end, transactions that
  write the tables its foreign keys point at; everybody who writes queued behind a step that waited for one long
  transaction; `MakeSince` left gaps between partitions. The tests had known foreign keys in
  one direction alone, and triggers not at all.
- **Locked by you on 2026-12-27:** the five additions that building it needed (partition.md §11), "Lock them".
- **Reviewed by Gemini,** twice: nothing holds the first half (#47 has its points for later). On the second half, which isn't
  built, three of four points were right and the design is corrected (#45): a renamed column lost its values, a write could
  slip in before the triggers, and `except` passed a file with one row twice and another missing.
- **Next:** the tags (roadmap M13.4). The second half waits for an app that needs it.

## 2026-12-26: every migration run is kept, and `Up` can run a skipped one (A13)

- **Decided by you:** every run is stored ("it should store all the runs instead
  of a single row"), and `Up` stops on a skipped file, asks with `AskSkipped`
  or runs it with `RunSkipped` ("Lock it").
- **Landed:** `Migrator.Runs`, `Run`, `Direction`, `UpOption`, `AskSkipped` and
  `RunSkipped`. `schema_migrations_run` has a row per run, in place of the row
  per version of the day before, which no release has had.
- **Decided for you:** R2 to R13 in interface §11, A13. The two that matter
  most: a late file leaves golang-migrate's number alone, so one that fails
  can be mended and run again; and an error is kept without the file's text or a
  row's values.
- **Checked** with 25 faults planted in the code. Two weren't caught at first: a
  `Force` below a version that had run, and a run whose context ended while its
  file ran. Each has a test now. Two more change nothing that a caller can see.
- **Next:** Gemini's review, then the tag `migrate/v0.9.0`.

## 2026-12-26: saga, a design for work outside the database

- **Asked by you:** whether operations outside the database can say what to do
  when they fail, in models.
- **Landed:** [saga.md](saga.md), a design and no code: a nested module
  `models/saga` for a call that must not be repeated, and for one that may be,
  a job (`jobs.WhenFailed`, `messages.Deliver`: one addition to each).
- **Locked by you the same day,** with the three choices of its §9: the home, one
  operation at a time, and the two additions.
- **Reviewed** by Gemini Neon on 2026-12-27: three ways to give money back for
  something that was done, all in the text only, all fixed (§10). One optional field
  is new, `Op.Lag`, with the setting `saga.lag` and three errors for staff (§3.6):
  locked by you the same day. How they got in: the first model had one process,
  no other side that acts late or forgets, and a `Done` that never fails, so
  nothing tried them. A second model now does.
- **A second look** the same day found three more, all of one kind: a time whose
  clock, or whose moment, the text didn't name. §3.3 is one rule now, a call's
  times are kept in its row, and the API is as you locked it. The models had missed
  them because no step in them took time; a third one gives each step a length.
- **A third look** on 2026-12-28 found two in what no model had: a key closed after
  the other side forgot it, and a closed key that nobody was told of. Both are fixed
  as rules (§§3.3, 3.6), and a fourth model has them. The API is as you locked it.
- **Next:** the two additions, in their own repositories. The module itself
  comes later, after a spike with two overlapping processes.

## 2026-12-25: a record of the migrations that ran (A13)

- **Landed:** `ErrSkipped`, `Status.Skipped` and the table
  `schema_migrations_run`. An app found it: a database that has run 1 and 3 was
  current with files 1, 2 and 3, and the table of 2 wasn't there.
- **Postmortem.** How it got in: golang-migrate's one number was taken for a
  record of what ran. It is one only while files come in the order of their
  numbers. Why nothing caught it: every test had one set of files, or a set
  and an older one; none had a file that came late. What catches it now:
  `TestASkippedMigrationIsRefused`.
- **Decided for you:** R1 to R6 in interface §11, A13.
- **Next:** Gemini's review, then the tag `migrate/v0.9.0`.

## 2026-12-25: filters that know whose rows they keep (A14)

- **Landed:** `Is`, `Not`, `From`, `To`, `Before` and `Has` on `column.Column`,
  `column.Only` and `column.Where`. Tested on PostgreSQL with a value of each
  kind, as sqlc gives it and as Go code writes it.
- **Decided for you:** W1 to W6 in interface §11, A14. Additive: `listing.Filter`
  and every generated file stay as they are.
- **Tried first in an app:** its filters were changed over, and its page tests
  pass. That settled `Where`: many of them narrow a listing method directly, and
  a filter in a `Query` would have lost whose rows it is about.
- **Next:** a cross-model review, then tag `v0.9.0`; ui's link to a filtered
  table (its A29) waits for the tag.

## 2026-12-22: columns that hold several values (A12)

- **Landed:** `column.Many`, `Column.Elem`, `Value.Many` and `column.Each`;
  `listing.Has`; the `views` generator writes a column for an array of text,
  integers or an enum. Tested on PostgreSQL with empty arrays, null ones and
  nulls inside. An app's list pages found it: filters by a record that
  another table links to.
- **Decided by you (2026-12-23):** the filter is welcome, and `column.Value` no
  longer compares with `==` ("Accept it"). N1 to N6 in interface §11, A12, were
  decided for you.
- **Fixed in review, before it merged:** an array of `pg_catalog."char"` in a
  view got a column, and the models package panicked when it was initialized; a
  nil pointer among options was a value that panics when it is used; `Field`
  took the kind Many for a `driver.Valuer` and failed on a row. How they got
  in: the types sqlc has no Go type for were a list of those met so far, and
  each nil was looked for at one level only. Why nothing caught them: the
  fixture writes its types without a schema, and the tests had no such nil. The
  generator now lists what sqlc does read, and `TestArrays` has each way sqlc
  writes an array's type.
- **Not a fault, kept:** an array of 0 dimensions stays out of the set. sqlc
  writes them for columns of PostgreSQL's own catalog, whose field is no slice.
- **Next:** tag `v0.8.0`, then ui's filter on such a column (its A24).

## 2026-12-22: columns of rows that no view has (A11)

- **Landed:** `column.Of`, for tables whose rows a program works out. An app's
  pages found it: tables with each column written out.
- **Decided by you (2026-12-23):** it stays in models (O1): "Keep it in models".
  What the database holds always gets a view (O6); the interface and the skill
  say so, with an example of what must not use `Of`. O2 to O5 were decided for
  you.
- **Fixed in review, before it merged:** a nil function was found only when a
  row was read; a named string or integer with a `Value` method was read
  through it, so its column could fail or be null on some rows; a `uint64` past
  int64 turned negative (`uint` and `uint64` are now refused where the column is
  declared); a zero time in a zone kept its zone beside `Null`. How they got in:
  `Of` reused `Field`, which reads what a database wrote. Why nothing caught
  them: its tests had one plain type of each kind. Each has a test now.
- **Next:** tag `v0.8.0`.

## 2026-12-22: no Arabic written in the repository

- **Asked by you:** no Arabic letter in the code, and the English written
  beside one goes with it (2026-12-22).
- **Landed:** the translations test of the generated labels makes a translation from the
  label's own text (`translated`), and finds the keys through the labels
  instead of writing their names again.
- **How it got in:** the test wrote a second language by hand, and nothing
  looked for it. neozp's `tools/agents/check` now does.
- No change to the exported API.

## 2026-12-22: A10, column sets for reports (M12.1)

- **Asked by you:** approved on 2026-12-22, additive. A `:many` query whose
  name ends in `Report` gets `<Query>Columns`, as a view gets `<Type>Columns`
  ([ADR 0011](adr/0011-column-sets-for-reports.md), interface §11, A10).
- **Landed:** the `views` generator writes the
  sets, `labels` writes their labels as if each report were a view named after
  its query. The code that decides a column's kind is shared. The golden files
  passed unchanged before the fixtures gained a report, and a test keeps it
  so. The shop fixture has two reports; their getters run on PostgreSQL's
  rows, with sqlc's defaults and with pointers and overrides. The example has
  `OrdersReport`.
- **Decided** for you, overturnable: `views` refuses a report it can't match
  and `labels` only leaves it out; the query's comment isn't the title; a
  report whose row type only sqlc's options decide is refused.
- **For you to know:** an upgrade can stop a run that worked, when an app has a
  `:many …Report` query that can't be matched. One rename ends it.
- **sqlc's types:** without a `database:` in its config, sqlc v1.29.0 types
  every `sum` as `bigint` NOT NULL, and gives `max` no type. So
  `sum(int8)` isn't `numeric` in a report unless it is cast. The docs say to
  cast.
- **Two bugs found and fixed**, both in code that didn't compile:
  - A query named `Any` hid the `any` in every getter. It got in with A5
    (v0.5.0), which put `any` in the views file and didn't add it to the names
    a query may not hide. Nothing caught it, because the list is kept by hand
    and its tests hold the same names. The new test covers `Any`; whoever adds a
    predeclared name to a template adds it to the list and the test.
  - An enum's constant could have the name of a view's column set. A4 checked
    queries, relations and enum types, not constants. One function now checks
    all four, for views and reports, with a test for each.
- **Fixed in review, before it merged:** a set could still take the name of an
  enum's `Null` type or of a query's constant (`feesReport` beside
  `FeesReportColumns`), and the code didn't compile; a request with an empty
  `original_name`, or an enum typed with its schema, had its report refused; and
  a name with a digit first or a hyphen passed, though sqlc itself takes
  neither. How it got in: the list of sqlc's Go names was written from the
  types an app uses, not from everything sqlc declares. Why nothing caught it:
  every fixture's names begin with a capital, and the requests are those one
  version of sqlc wrote. Each case has a test that fails without its fix.
- **One bug found and not fixed:** a `"char"` column (PostgreSQL's one-byte
  type) in a `_view` relation panics when the models package is initialized,
  since A5: models reads it as Text and sqlc gives it `interface{}`. Leaving it
  out of the set would break an app that overrides the type, and models can't
  see overrides. It is in interface §7.
- **Reviewed** by Gemini (M12.2): five points, all fixed; clean at 68879d2.
- **Next:** tag `v0.8.0`, for the root module alone.

## 2026-12-16: project skills for Claude and Gemini (docs and CI only)

- **Asked by you:** "Add skills to the repos" (2026-12-16): the neozp skills
  lived only in `~/.claude/skills` on one computer, so cloud sessions and agy
  never loaded them.
- **Landed:** `.claude/skills/models/SKILL.md`, brought up to this repository's
  current release, plus neozp's design rules (`.claude/skills/neozp/`,
  vendored from epistemer/neozp); identical copies in `.agents/skills/` for
  agy; `AGENTS.md` with a Skills section, which `CLAUDE.md` and
  `GEMINI.md` import; a `Skills` CI job running neozp's `tools/agents/check`
  (copies identical, the skill changed with the API, release tags listed).
- **Next:** update the skill in the same pull request as any public API
  change.

## 2026-12-14 — counter/v0.1.0 and migrate/v0.8.1 tagged (M11.3)

- **Landed:** `counter/v0.1.0` and `migrate/v0.8.1` are tagged on the
  commit with the review's fixes. M11 is done.
- **Next:** nothing on M11. Apps move to `counter/v0.1.0` when they first
  use counters.

## 2026-12-14 — fixes from the cross-model review (counter, migrate)

Gemini's review (agy, each finding checked by Claude) of counter and the A8
seeds; tests written first.

- **counter:** `Lock` sorts a month before its days, so a transaction doing
  `Add(day)` then `Add(month)` deadlocked against `Lock` (reproduced). The
  order is now documented on `Lock` and `Add`, with a test that adding in it
  doesn't deadlock. **Decided** for you, overturnable: document the order
  rather than add an API that adds to several counters. The CHANGELOG dates
  counter/v0.1.0 today.
- **migrate:** a context cancelled after `Run` returned aborted the commit,
  so `Ended(false)` could follow a commit the server made. The commit now
  can't be cancelled; a commit error asks the database whether the seed is
  recorded. **Decided** for you: when that can't be told either, `Ended`
  isn't called and the error says the outcome is unknown (the field has no
  "unknown"). The check takes a pool connection for at most ten seconds.
- Not changed (minor): `Lock`'s no-op update can give 40001 under
  repeatable read; `Get` relies on evaluation order.
- **Next:** tag `counter/v0.1.0` and `migrate/v0.8.1` on the merge commit,
  from your computer. This fix hasn't had a second-model review.

## 2026-12-11 — A9: counters per period (M11.1, M11.2)

**Decided** by Claude as owner under neozp D19 (additive is the package's
call), so you can overturn it: [neozp#26](https://github.com/epistemer/neozp/issues/26)
is a nested module, `github.com/epistemer/models/counter`
([ADR 0010](adr/0010-counters-per-period.md), amendment A9, interface
§4.10).

**Landed (on the PR):**
- `Schema` (table `counters`, amounts `numeric`, a check on the period's
  text), and `Get`, `Add` and `Lock` over the app's `pgx.Tx`.
- `Span` (`Day`, `Month`), `Period` (`String`, `Next`, `ParsePeriod`) and
  `Calendar` (`In(loc).Period(span, t)`).
- `Lock` creates a zero row where none exists and locks in a fixed order.
  Its test runs twelve events at once against a limit of three on a
  counter with no row: exactly three pass. With `Get` in its place, five
  passed in a trial run.
- CI: the module joins staticcheck, the tidy check, the race tests and the
  PostgreSQL job.

**Review:** not cross-family. Gemini (agy) can't be reached from this
cloud session. A Gemini review is owed before `counter/v0.1.0` (M11.3).

**Decided by you** the same day: it lives in models (ADR 0010 C1).

**Waiting on you:** the merge, since this repository doesn't auto-merge.

## 2026-12-11 — A8: seeds that call the app's functions (M10.1)

**Decided** by epistemer on 2026-12-11, locking A7 (neozp D18): a seed may
be a Go step that calls the app's own functions, not only SQL.

**Decided for you** (additive, so the package's call under neozp D19; you
can overturn it): the shape is one optional field, `Seed.Ended(ctx,
committed)`, called once the seed's transaction has committed or rolled
back, before the next seed, and never for a skipped seed. An app wraps the
`pgx.Tx` in its own transaction type in `Run` and runs that type's
after-commit hooks in `Ended`. ADR 0009 D5 no longer says "SQL only".
Alternatives in [A8](interface.md#a8-seeds-that-call-the-apps-functions-2026-12-11-for-migratev080).

**Landed:** `Seed.Ended`, its test against PostgreSQL (after a commit,
after a failing `Run`, after a failing commit, skipped seeds, order), the
interface, the ADR note, README and CHANGELOG. A failed commit's error now
names the seed.

**Checked:** an app's whole suite passes with its seeds moved onto
`Ended`, in one `Seed` call under one lock.

**Review:** not cross-family. agy isn't reachable from this cloud session;
a Gemini review is a follow-up.

**Tagged:** `migrate/v0.8.0` on the merge of #22, pushed by epistemer; it resolves through the module proxy, and an app requires it (M10.2).

**Waiting on you:** nothing.

## 2026-12-11 — A7: migrations and seeds (v0.7.0, M9.2–M9.4)

**Locked** by you on 2026-12-11, with the defaults of M1–M8.

**Landed:**
- The nested module `migrate`: `Migrator` (`Up`, `To`, `Force`, `Status`,
  `Seed`) on golang-migrate v4.20.1 and pgx v5.9.2, and `migratetest`
  (`Pool`, `RoundTrip`, `Fixtures`). The root module's go.mod is unchanged.
- The shop fixture's `schema.sql` is now two migrations, and the requests
  change only in `settings.schema`. gentest's PostgreSQL tests use
  `migratetest`, and round-trip the shop's migrations.
- The example migrates, seeds a demo shop once and lists it.
- CI runs the module's tests and every database test of gentest and the
  example in the PostgreSQL job.

**Found while building:**
- golang-migrate's `GracefulStop` races with itself under `-race`. The
  runner now steps one migration at a time and checks the context before
  each, which keeps A7's contract.
- `Seed` takes a second connection from the pool, now written in §4.8.
- The PostgreSQL job used to run only gentest's listing tests; it now runs
  all of them.

**Review** [0018](reviews/0018-release-v0.7.0.md): not cross-family. No
Gemini model was free; all were cooling down for about 70 hours. The
session's advisor caught the release's one real bug: a second replica that
started during a migration read the database as dirty. `Up`, `To` and
`Seed` now hold one lock of the runner's own, and `TestReplicas` passes. A
Gemini review is a follow-up on the board.

**Tagged:** `v0.7.0` and `migrate/v0.7.0`. Both resolve through the
module proxy and build in an empty module, and the root module's `go.mod`
and `go.sum` are unchanged since v0.6.0.

**Next:** Confab, in the example repo, can move `db/schema.sql` into
migrations and use the runner (a follow-up on the board).

**Waiting on you:** nothing.

## 2026-12-11 — migrations and seeds, the design (M9.1)

**Decided** by epistemer on 2026-12-11: models owns the migration runner and
a test kit (superseding neozp D12 R3, now neozp D17), runs seeds too, and
keeps golang-migrate as the engine.

**Landed (docs):** [ADR 0009](adr/0009-migrations-and-seeds.md), roadmap M9
and the [draft of amendment A7 (now [interface §11](interface.md#a7-migrations-and-seeds-2026-12-11-for-v070)): the nested module
`migrate` (`Migrator`: `Up`, `To`, `Force`, `Status`, `Seed`) and
`migratetest` (a database per test, a round trip, fixtures), with eight
choices, each with a default.

**Spike S3** (golang-migrate v4.20.1, PostgreSQL 16) corrected the first
draft:
- a file is atomic;
- `To(0)` must be `Down`;
- an enum value can't be used in the file that adds it;
- a throwaway schema can't isolate an extension (`pg_trgm`), so tests
  get a database each (about 0.14 s apiece);
- `New` creates `schema_migrations` and holds one connection.

**Review** [0017](reviews/0017-migrate-design.md): not cross-family. Every
Gemini model, and Claude through agy, was cooling down for about 70 hours,
so the session's advisor reviewed it. Seven findings, all taken. Four were
checked and confirmed in S3. The others: seeds survive a down, seeds race
between replicas, and a database newer than its files. M9's release review
goes to Gemini.

**Locked:** A7, by you the same day, with the defaults of M1–M8.

## 2026-12-02 — A6: a listing that skips its total (v0.6.0, M8)

**Decided** by epistemer on 2026-12-02 (neozp D13), the default of the board's
"models: a listing option to skip the total".

**Landed:** `listing.Query.NoTotal`; `listing.Build` ignores it (the cross-model
review showed that an empty count statement would break code generated
before A6); the views template returns `-1` and runs no count; the
generated files of `gentest` and the example regenerated; interface A6,
CHANGELOG, roadmap M8 and the models skill. Tests: `Build`'s case, and six
cases of the PostgreSQL listing table (a page that would count, the whole
listing, a short last page, past the end, no match, a search and a filter)
that count no query and give -1.

**Cross-model review** ([0016](reviews/0016-a6.md), Gemini 4 Carbon (High)):
five findings. Taken: `Build` unchanged (an empty count statement would fail
at run time for code generated before A6, once ui sets `NoTotal`), the docs
say "on success" and what a field-by-field `Source` must copy, and the extra
tests. Kept as decided: `-1` even when the rows tell the total.

**Decided for you:** the total is `-1` on success whenever `NoTotal` is set,
even when the rows would have told it: a read of it shows up in a test on a
small fixture.

**Next:** ui sets `NoTotal` in `ui/remote` (ui's own amendment).

**Waiting on you:** nothing.

## 2026-11-24 — A5: Confab iteration 1 (v0.5.0, M7)

**Locked** by epistemer on 2026-11-24 with every default (A5.1a–c,
A5.3a–b), from Confab's findings F5, F8, F15, F19 and F28 and epistemer's
answers on the board. ADR 0008 for A5.1. **Released** as v0.5.0 (#16), checked through proxy.golang.org.

**Landed:**
- F2 (#15, docs only): `table_prefix`'s trade-off, that sqlc keeps the
  prefix in its Go names, in interface §3 and the README.
- A5.1: `column.Field`; every getter but an enum's calls it, so one views
  file serves sqlc's defaults and `emit_pointers_for_null_types` with
  overrides. `gentest/shopptr` is the shop's sqlc Go with pointers and
  overrides (decimal, uuid, time.Time, time.Duration, an app's
  int64 type). It reuses shop's generated files with the package renamed,
  and a PostgreSQL test reads the same rows through both configurations
  to identical values. `shop_kinds_view` gains `timestamptz` and
  `interval`.
- A5.2 text methods on enums, A5.3 the `pgx` generator with
  `RegisterTypes` (tested against PostgreSQL: `[]OrderStatus` fails before,
  works after), A5.4 `option.Static`, A5.5 enum text made readable.
- The example uses pointers, time overrides and `RegisterTypes`.

**Who did what:** M7.2 (`column.Field`, `option.Static`) by Gemini 4
Hydrogen (Medium), about 72k tokens; M7.3 (text methods, readable values,
`pgx`) by Gemini 4 Hydrogen (High), about 199k tokens. Both ran in
worktrees outside the repo, and Claude reviewed them. Argon was cooling
down until about 2026-11-28. Claude did M7.4 and M7.5.

**Review** ([0014](reviews/0014-a5.md)): Gemini 4 Hydrogen (High), about
96k tokens. Twelve findings; seven changed the code or docs:
- `enums` refuses a query constant that hides `fmt` and the file's other
  names;
- a Valuer's named basic result is read;
- a pointer to an interface is refused at init;
- pgtype fields are read without reflection per row.

These are recorded as clarifications in A5.

**Decided for you:** the board's M1–M5 are A5.1–A5.5 here, since M1–M7
name this repository's milestones. The `db_type` spellings sqlc v1.29.0
matches are documented (it silently ignores `pg_catalog.timestamptz` and
`timestamp`).

**For Confab** (not edited here):
- It can delete `internal/pg`, its hand-written `LoadTypes` in
  `AfterConnect` (use `models.RegisterTypes`), and `dataLabel` (use
  `option.Static`).
- It should switch its sqlc config to `emit_pointers_for_null_types: true`
  with overrides, including `date` and `timestamptz` to `time.Time`, which
  stay pgtype otherwise. Then add `pgx` to models' generators.

**After the tag:** v0.5.0's docs gave pgx v5.6.0 as `pgx`'s minimum;
pgx's changelog puts `LoadTypes` in v5.7.0, and v5.6.0 lacks it. Docs on
`main`, README, CHANGELOG and the skill now say v5.7.0, recorded in A5;
the tag's code is unaffected.

**Second review** ([0015](reviews/0015-a5-docs-and-fixes.md)): Gemini 4
Hydrogen (Medium), about 52k tokens, of what 0014 didn't see: F2, A5's
interface and ADR text, and the fix commit. Ten of its 13 findings were
valid: two edge bugs in `column.Field` and contract wording. **Released**
as v0.5.1 (#17), checked through proxy.golang.org.

**Waiting on you:** nothing.

## 2026-11-22 — A4: column sets for views (v0.4.0)

**Accepted** by epistemer with the defaults of M1–M5 (ADR 0007).
**Released** as v0.4.0 (#14), checked through proxy.golang.org.

**Landed** (Claude):
- package `column` (`Kind`, `Value`, `Column[R]`, `UUID`);
- `views` writes `<Type>Columns` beside each `List<Type>`. The jq maps
  each SQL type, nullable or not, to its kind and getter as sqlc's pgx/v5
  types it; a type no kind takes is left out and named.
- The fixture gains `shop_kinds_view`, a column of every kind, nullable
  and not, and an array and jsonb that are left out. A test reads every
  getter, set and null, with its label and options.
- interface §4.3 and the new §4.6, §2's needs, §6's two refusals, §7's
  two limits, the ADR's correction (a need, not a refusal), CHANGELOG.

**Review** ([0013](reviews/0013-column-sets.md)): Gemini 4 Argon
(Medium), about 27k tokens. Ten findings; six changed the code or docs:
- numerics read from their exact digits, NaN and ±Inf included;
- infinite dates and times marked, not read as year 1;
- the clashes of `column` and `<Type>Columns` refused;
- a type qualified with the default schema found.

Rejected, after checking sqlc v1.29.0's mapping: `citext` and `name` as
`interface{}`.

## 2026-11-16: interfaces for UI packages (M6, v0.3.0)

- **You said** (2026-11-16): moving an existing app onto neozp is out of
  neozp's scope, and what a model layer needs from table and form packages
  becomes interfaces models owns. The roadmap no longer plans or waits for
  a move; `v1.0.0` is simply your call. Both rules are in your global
  CLAUDE.md, and the skill's section on moving an app over is gone.
- **You decided:** `option.SelectOption` (`Value()`, `Label()`) in a new
  package; `All<Type>Options()` as a function; `List<Type>` takes a
  `listing.Source`, which `listing.Query` implements; `listing.Labeler`
  declared now. Recorded as ADR 0006 and amendment A3.
- **Landed:** package `option`; the enums file gains `Value()` and
  `All<Type>Options()`; `listing.Source` and `listing.Labeler`; a refusal
  for an option list named like an enum's type or constant; the example
  lists options; README, CHANGELOG and the skill.
- **Review 0012** by Gemini 4 Argon (Medium), about 46k tokens: seven
  findings, four accepted (two in part), three rejected. Its worry that
  `Labeler` makes a query per row was wrong, as you pointed out: a table
  calls it once per link filter, and rows get their text from the views'
  joins. The docs now say so.
- **Tagged:** `v0.3.0`.
- **Waiting on you:** nothing.

## 2026-11-15: v0.2.0, listings of views (M5.2–M5.6)

- **You approved** amendment A2; it is in interface.md (§4.3, §4.4, §6,
  §7, §11).
- **Landed:** package `listing` ([#10](https://github.com/epistemer/models/pull/10)),
  the `views` generator ([#11](https://github.com/epistemer/models/pull/11)),
  and the example's listing, the docs and the skill (M5.5, M5.6). A new CI
  job runs the generated methods against PostgreSQL 16 on Linux.
- **On a large schema** (ADR 0004's addendum): every view gets its method,
  with its columns in the view's order; nothing refused; the models package
  compiles; warm run 1.9 s.
- **Reviews:** 0009 by Gemini 4 Argon (Medium), about 20k tokens (a typed
  nil got past the nil check); 0010 by Argon (Medium), about 80k tokens
  (sqlc makes `oxen_view` `OxView`; a query named `Max` hid a builtin);
  0011 by Gemini 3.8 Flash (High), about 178k tokens, on the docs and the
  skill (the skill's example used columns its view lacks; `Querier` needs
  `emit_interface`). The PostgreSQL test also caught a bug of mine: past
  the last page, the total was the offset.
- **Decided for you,** as clarifications under A2 (interface §11): a query
  named `Listings` isn't refused (it declares no type); the total's floor
  holds only when rows came back; `oxen` names follow sqlc; control
  characters are refused; a query constant hiding any name the views file
  uses is refused, not only `listing`. Each refuses only apps whose
  generated code couldn't compile. You can overturn them.
- **Tagged:** `v0.2.0` on 2026-11-16, after #12 merged; it resolves
  through the module proxy.
- **Next:** v1.0.0 still waits for an app's business code to run on models.
  For views, a table must produce a `listing.Query`, which is the future
  admin-table package's job. The backlog: `rename` and
  `initialisms` parameters, several requests or schemas, option types with
  the forms package, and `IN`/`IS NULL` filters if an app needs them.
- **Waiting on you:** nothing.

## 2026-11-15: listings of views, the design (M5.1)

- **Why now:** v0.1.0 finished the roadmap. An app's list pages still need
  one thing from models: a way to page, search and filter a view. The other
  backlog items wait for a forms package or for an app that needs them.
- **You decided** (2026-11-15): the query is models' own `listing.Query`,
  a method returns `([]T, int64, error)`, views are the relations whose
  names end in `_view`, and pgx/v5 only.
- **Spike S2** (scratch folder, PostgreSQL 16 in a throwaway container):
  sqlc's request doesn't mark views; `_view` names aren't made singular;
  pgx v5 encodes `any` filter values by column type (enums, numeric,
  dates); `CAST(col AS text) ILIKE` with escaping works for every type.
- **Landed:** [ADR 0005](adr/0005-view-listings.md), roadmap M5, and the
  draft of amendment A2 (now [interface §11](interface.md#a2-listings-of-views-2026-11-15-for-v020)).
- **Review 0008** by Gemini 4 Argon (High), about 49k tokens: twelve
  findings, nine accepted (two in part). Three of its claims about sqlc
  were wrong when checked, though two still became a refusal and a limit.
  The real catches: the search's `OR` needed parentheses, or a filter
  would apply to the last search column only; a query named `Listing`
  hides the package; a `nil` filter value is now an error.
- **Waiting on you:** approving A2's text (M5.2): the names `views`,
  `List<Type>`, `Listings`, and package `listing`'s API.

## 2026-11-14: v0.1.0 (M4)

- **Landed:** the README with a quickstart (followed in an empty module,
  from `go mod init` to `go tool genx check`), the CHANGELOG, and the
  `models` skill in `~/.claude/skills/models/`.
- **Review 0007** of the release by Gemini 4 Hydrogen (High), about 161k
  tokens: seven findings, five accepted, one in part. Two changed code:
  `dir` is now checked against genx's path rules on every run, and two
  enums that sqlc names alike (`user1`, `user_1`) are refused.
- **Decided for you:** interface amendment A1, that refusal. sqlc's own Go
  breaks there too, so it changes no working app; listed in interface §11
  so you can overturn it.
- **Tagged:** `v0.1.0`.
- **Next:** v1.0.0 waits until an app's business code runs on models (the
  roadmap's rule). The backlog: sqlc's `rename` and `initialisms` as
  parameters, several requests or schemas, option types with the forms
  package, views' query builder.
- **Waiting on you:** nothing.

## 2026-11-14: the example (M3.1)

- **Landed:** [examples/shop](../examples/shop/README.md), interface §2 as
  an app writes it: sqlc and genx as its tools, `table_prefix: shop_`, a
  `go:generate` that runs genx, `genxtest.AssertGenerated`, and a French
  translation shown through `Label()`, a variable and `L10n(path)`. CI
  builds it, runs `go tool genx check` and its tests on all three OSes.
- **Found:** an app's first run needs `go mod tidy -e`, because `main.go`
  imports the models package before sqlc has written it. The quickstart
  (M4.1) says so.
- **Review 0006** by Gemini 3.8 Flash (High), about 278k tokens: seven
  findings, five accepted, one in part.
- **Next:** M4, the quickstart, the skill and `v0.1.0`.

## 2026-11-14: the generators (M2), and a large schema on them (M3.2)

- **Landed:** `genx.meta.yaml` and `enums.go.tmpl` at the module root, with
  every check of interface §6. [ADR 0003](adr/0003-test-module.md): a
  nested module, `gentest`, tests them: package `shop` is generated from
  the shop fixture by its own `genx.yaml` (sqlc through the pinned tool,
  then models and i18n) and checked by `genxtest.AssertGenerated`; golden
  files cover the defaults, other `dir` and `package` values and the schema
  without enums, each rendered twice; 26 refusal cases run against both
  generators; `i18ntest` reads translations back through `Label()`, the
  variables and `L10n(path)`.
- **The fixture** gained an enum with no values, so its `Label()` is
  compiled too.
- **Review 0005** by Gemini 4 Hydrogen (High), about 79k tokens: six
  findings, three accepted. The real catch: the `L10n` check would have
  refused a table like `\u00e9l10n`, because it read letters outside ASCII the
  way `struct_name` does, not the way sqlc does.
- **M3.2, a large schema** ([ADR 0004](adr/0004-models-on-a-large-schema.md)):
  the merged generators, with the table prefix as a parameter, give every
  key and variable as expected, refuse nothing, and compile. A warm run
  takes 1.9 s, of which sqlc is 1.2 s. Committing a request of several
  megabytes costs about 344 KB of git objects, and a one-column change about
  4 KB, so it stays committed.
- **Next:** M3.1, an example app; then M4, the quickstart, the skill and
  `v0.1.0`.
- **Waiting on you:** nothing.

## 2026-11-14: the interface, drafted and locked (M1.5)

- **Landed:** [interface.md](interface.md), the draft for your freeze: what
  an app writes (§2), the three parameters (§3), the two generators and
  their files (§4), every naming rule with sqlc's numbering spelled out
  (§5), the refusals (§6), the limits (§7), and what a later change to it
  would mean (§10).
- **Review 0004** by Gemini 4 Hydrogen (High), about 55k tokens (Argon was
  cooling down): fifteen findings, twelve accepted (three in part). The
  main changes: refusals for names that can't become Go identifiers and for
  a missing default schema; `package` checked by an exact pattern; sqlc's
  duplicate numbering stated as an algorithm (checked: sqlc itself breaks
  on `value_1` then `!!`); white space listed by character; §7 corrected
  row by row.
- **Decided for you, in the draft:** paths use SQL names (ADR 0001 D5);
  both generators make every check; an enum with no values gets a `Label()`
  that returns nil; message wording isn't part of the contract.
- **Locked by you** on 2026-11-14, as drafted. M1 is done.
- **Next:** M2, the generators.

## 2026-11-14: the fixture (M1.2)

- **Landed:** [testdata](../testdata/README.md): two public toy schemas
  (`shop`, which covers every naming case of ADR 0001's D4, D7 and D9, and
  `plain`, with no enums), the requests sqlc v1.29.0 makes from them, and a
  nested module pinning sqlc as a `tool`. A new CI job regenerates both and
  fails on any change, on all three OSes.
- **Checked:** sqlc's own Go for `shop` and the spike's generators agree on
  all 19 enum constants (numbered duplicates, an empty value, `caf\u00e9`, the
  `id` initialism, a leading digit), and `go vet` passes with i18n's
  generated Go.
- **Found:** sqlc v1.29.0 parses SQL in WebAssembly, so it needs no cgo,
  which ADR 0001 had assumed. Each request is 2.1 MB but about 37 KB
  gzipped, which is roughly what git stores.
- **Review 0003** by Gemini 3.8 Flash (High), about 260k tokens: five
  findings, three accepted.
- **Next:** M1.5, the interface draft for your freeze.
- **Waiting on you:** nothing yet; the freeze will be.

## 2026-11-14: genx v0.2.0 has parameters (M1.3, M1.4)

- **Landed in genx:** amendment A4 as you approved it
  ([genx PR #15](https://github.com/epistemer/genx/pull/15)), tagged
  `v0.2.0`. A metafile declares `params:`, an app sets them in the map form
  of its `use` entry, and every query reads them as `$params`;
  `genxtest.RenderParams` tests with other values. genx's e2e script
  `params.txtar` runs this package's shape (`dir`, `package` defaulting to
  null, `table_prefix`) end to end.
- **Decided for you, in genx:** values belong to the `use` entry; `$params`
  is `{}` without declarations; values aren't checked beyond their JSON
  type. genx's status log has the rest.
- **Next:** M2 on genx `v0.2.0`: the spike's `def params:` becomes the
  metafile's `params:` and `$params`.
- **Waiting on you:** nothing.

## 2026-11-14: ownership, ADR 0001, the roadmap, spike S1 (M0, M1.1)

- **Landed:**
  - Ownership delegated to Claude until `v1.0.0`, on genx's terms
    ([ownership.md](ownership.md)).
  - [ADR 0001](adr/0001-models-on-sqlc.md): two trivial generators,
    `labels` (a `labels/v1` file for enum values, tables, views and
    columns) and `enums` (`Label()` per enum type), over sqlc's request,
    with parameters from genx.
  - [roadmap.md](roadmap.md): M0 to M4 and `v0.1.0`.
  - [Review 0001](reviews/0001-design.md) of both, by Gemini 4 Hydrogen
    (High), about 59k tokens (Argon was cooling down for 21 hours): twelve
    findings, ten accepted (two of them in part), two rejected. The
    biggest changes: uniqueness checks on every key, path and variable,
    the fixture moved before the freeze, and S1 widened to every label.
- **Decided by you (2026-11-14), each as recommended:** parameters in genx
  `use` entries (D2); the keys' form, and `L10n` variables (D4, D6);
  `Label() i18n.TKer` as the only enum method (D10); enums and labels in
  `v0.1.0`, the view builder later (D13).
- **Decided for you:** everything else in ADR 0001: paths are the names in
  SQL (D5); comments are the English text (D7); one schema and one request
  (D8); sqlc's naming defaults only (D9); the root package holds only the
  metafile (D11); the request is committed (D12).
- **M1.1, spike S1** ([ADR 0002](adr/0002-spike-s1-labels.md), PR #2):
  on a large schema in a scratch folder, every key and every variable came
  out of the spike's trivial generators, and the
  `Label()` methods compile with sqlc's models and i18n's Go. Review 0002
  by Gemini 3.8 Flash (High), about 247k tokens: seven findings, five
  accepted. One corrected me: every variable starts with `L10n`, so only
  enum names need the non-ASCII refusal.
- **Decided by you for genx amendment A4 (M1.3), each as recommended:**
  parameters are declared per metafile (`params:` with `doc` and
  `default`); an app sets them in a map form of its `use` entry
  (`{generators, params}`), the list form staying valid; an unknown
  parameter, or a value whose JSON type differs from a non-null default's,
  is an error; queries (`defs`, `units`, `out`) read `$params`, templates
  see only the unit; `genx list` shows the values; genxtest gains
  `RenderParams(t, dir, generator, params map[string]any, inputs ...Input)`.
- **Next:** M1.3, A4 in genx, in its own session; then M1.4 (genx
  `v0.2.0`). M1.2, the fixture, can go alongside.
- **Waiting on you:** nothing until the freeze (M1.5).

## 2026-11-14: the repository is prepared; no work has started

Done by the session that released genx `v0.1.0`, at epistemer's request, so
another session can start the package.

- **Landed:**
  - The module, the MIT license, and CI with the same 12 jobs as cfgx, i18n
    and genx.
  - [brief.md](brief.md): what the package is for, what an app needs, what
    is proven, what is already decided, and eight open questions, each with
    a default.
  - [spikes/s4](spikes/s4/README.md): the two trivial generators of genx's
    spike S4, rebuilt and checked again with genx `v0.1.0`. `enums`
    gives the same Go as a hand-written generator did; `enum-labels` writes a
    label per value.
  - On GitHub, merged branches are deleted automatically.
- **Decided for you:** nothing. The brief's defaults are suggestions.
- **Next:** the first working session. The brief's §7 has the order the
  other packages followed.
- **Waiting on you:**
  - Delegating ownership, in the session that starts the work.
  - The brief's open questions. The first one decides the rest: how a
    generator learns an app's Go package and table prefix, which genx
    `v0.1.0` can't pass to it.
