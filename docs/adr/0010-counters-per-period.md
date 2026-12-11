# ADR 0010: counters per subject and period

| | |
|---|---|
| Status | Accepted by Claude as owner on 2026-12-11, under neozp D19 (an additive change is the package's call); epistemer can overturn it. Where it lives (C1) decided by epistemer on 2026-12-11: in models |
| Date | 2026-12-11 |
| Roadmap item | M11.1 |
| Deciders | Claude proposes and builds, as models' owner; epistemer can overturn any choice |

## Context

[neozp#26](https://github.com/epistemer/neozp/issues/26): limits such as
"at most N transfers, or this much money, per day" or "per calendar month"
need a count and a sum for each subject and period, read and changed in the
same PostgreSQL transaction as the event that feeds them. Otherwise two
events at once can both pass a limit, and an event that rolls back still
counts. No neozp package offers this. The issue asks for:

- the day and the calendar month in the app's own time zone, as values a
  rule can name;
- `Get(ctx, tx, key)` and `Add(ctx, tx, key, count, amount)`, with exact
  decimal amounts;
- both in the app's transaction;
- guidance, or a helper, for the lock that makes a check against a limit
  safe.

The first app that needs it keeps stand-in code of its own: a table
`counters` keyed by subject, name and period text, with `Get` and an
upserting `Add`. It reads counters from four places, writes them from five,
and takes events back in a past period.

jobs (neozp D15) and the audit trail (neozp ADR 0003) set the pattern for
work in the app's transaction: the caller passes its `pgx.Tx`, and the
package ships its SQL as a constant for the app's own migrations, which
models runs (neozp D17).

## Options

**C1. Where it lives** (decided by epistemer on 2026-12-11: in models).
- *A nested module of models, `github.com/epistemer/models/counter`*
  (taken). models already owns the app's PostgreSQL schema through
  `migrate` (D17). A nested module keeps pgx and the decimal library out of
  models' root module, as `migrate` keeps golang-migrate out. No new
  repository, CI or release train for about 250 lines.
- *A repository of its own, `epistemer/counters`*, like the audit trail's
  proposed `epistemer/audit`. Cleaner if it grows (rolling windows, more
  spans), and useful to an app that uses nothing else of neozp. Costs a
  fourteenth repository. Moving later is a new import path for apps, which
  is cheap while one app uses it.

**C2. The amount's type.** *`shopspring/decimal`* (taken): exact, widely
used, and what epistemer's apps already use for money. *`pgtype.Numeric`*
has no arithmetic. *int64 minor units* fits one currency's app but not the
issue's "exact decimals". The column is `numeric`; the package reads it as
text and writes it as text cast to `numeric`, so no pgx codec is needed.

**C3. Ids as text** (taken), as the audit trail's: one table serves apps
with bigint ids and apps with string ids.

**C4. Functions or a value.** *Package functions over a `pgx.Tx`*
(taken): there is nothing to configure, so a `New` would hold nothing. The
issue's own signatures are functions.

**C5. The lock.** *A helper, `Lock`* (taken), besides guidance in the
package's doc. The trap it removes: a `SELECT … FOR UPDATE` on a counter
that was never fed locks nothing, because there is no row. `Lock` inserts
a zero row where none exists, with `ON CONFLICT DO UPDATE`, which also
takes the row lock of an existing one, and locks several counters in one
fixed order so two callers can't deadlock. *Guidance only* would leave
each app to find the trap.

**C6. Periods.** *Day and Month only, named by a `Span`, made by a
`Calendar` of one zone* (taken). A `Period` names a date, not an instant;
its text (`2026-12-11`, `2026-12`) is what the table stores and
`ParsePeriod` reads, so an event taken back finds its own period again.
Weeks and rolling windows wait for an app that needs them.

**C7. The table's name.** `counters` (taken).

## Decision

A nested module `github.com/epistemer/models/counter`, PostgreSQL only,
with no store of its own: `Schema`, `Get`, `Add` and `Lock` over the
caller's `pgx.Tx`, and `Span`, `Period` and `Calendar` for the periods.
The interface is amendment A9 (interface §4.10, §11).

## Consequences

- An app copies `Schema` into a migration and passes its `pgx.Tx`.
- models' root module is unchanged. The new module's first tag is
  `counter/v0.1.0`.
- CI runs the module's tests, and its database tests in the PostgreSQL
  job.
- If epistemer takes the other side of C1, the code moves to
  `epistemer/counters` unchanged, and apps change one import path.
