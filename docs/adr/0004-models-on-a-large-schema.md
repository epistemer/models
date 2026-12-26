# ADR 0004: models v0 on a large schema (M3.2)

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-14 |
| Roadmap item | M3.2 |
| Deciders | Claude, as owner. Run on a large app's schema and queries in a scratch folder; nothing of it is committed |

## Context

The generators on `main` (M2) had to be checked on more than the toy
fixture: a large schema, with keys that translations are already stored
under. ADR 0001's D12 also left open what committing sqlc's request costs a
real repository.

## What was run

A scratch module with the schema and queries, sqlc v1.29.0 and genx
`v0.2.0` as tools, i18n `v0.2.0`, and models from this repository through a
`replace`. The manifest is interface §2's, with `table_prefix` set and the
other parameters at their defaults.

## Results

| Check | Result |
|-------|--------|
| Keys and variables | **All equal** to the expected ones, as in spike S1, now from the released metafile with the parameter |
| Refusals | None: the schema passes every check of interface §6 |
| Compile | sqlc's models, the `Label()` methods and i18n's Go pass `go vet` |
| `go tool genx`, warm | 1.9 s, of which sqlc is 1.2 s |
| `go tool genx`, first run after `go mod tidy` | 6.2 s (tool builds cached, generated files absent) |
| `go tool genx check`, warm | 2.0 s, `sqlc diff` included |

**Committing the request (D12).** The request is several megabytes.
Committed with the rest of the scratch module, the repository's objects took
344 KB after `git gc`. Adding one column to one table changed the request
where the column appears (in the table and in every query that selects it),
6 lines of the labels file and 2 of i18n's Go, and the objects grew by 4 KB.
Git's compression and deltas absorb the size; reviews see a readable diff.

## Decision

D12 stands: the request is committed. Nothing goes to genx's friction log:
parameters (A4), a foreign file and `sqlc diff` as a producer's check
worked as designed.

## Consequences

- An app whose translations use these keys keeps them all (ADR 0002's
  consequences).
- M3.1's example and the README quickstart can show interface §2 as is.

## Addendum: views (M5.5, 2026-11-15)

The same scratch module, with sqlc's `sql_package: pgx/v5` and `views`
switched on:

| Check | Result |
|-------|--------|
| Methods | One per type whose name ends in `View`, none missing |
| Columns | Every method selects its view's columns, in the view's order |
| Refusals | None |
| Compile | The models package, with the views file, passes `go vet` |
| Labels | Unchanged |
| `go tool genx`, warm | 1.9 s, as before; sqlc still takes most of it |
