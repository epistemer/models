# models — Roadmap

> Status: **accepted plan**, written 2026-11-14. Module:
> `github.com/epistemer/models`.
>
> | Document | Answers |
> |----------|---------|
> | [ADR 0001](adr/0001-models-on-sqlc.md) | *What* gets generated, and why that way |
> | `interface.md` (written in M1.5) | *What* an app writes and gets back |
> | this file | *In what order*, and *when each piece counts as done* |

## What gets built

Two trivial generators over sqlc's request, and no program:

```
sqlc generate  →  models/codegen_request.json (sqlc.request/v1, foreign)
                    → models: labels  →  models/zz_models.labels.json  →  i18n: labels  →  models/zz_models_i18n.go
                    → models: enums   →  models/zz_models_enums.go       (Label() per enum type)
```

## How to use this document

- **Ownership.** Claude owns models until `v1.0.0`, on the terms of cfgx,
  i18n and genx ([ownership.md](ownership.md), 2026-11-14).
- **IDs.** Every item has an ID (`M2.1`) and fits one PR or one focused
  session. Branch names, PR titles and commit subjects start with the ID.
- **Interface first.** M1 ends by freezing `docs/interface.md`. After that a
  change to what an app writes or gets back is an amendment.
- **Versions.** The first usable release is `v0.1.0`. `v1.0.0` is
  epistemer's call. It waits until Confab uses models's whole surface with no open bug or
  contradiction finding against it ([neozp D2](https://github.com/epistemer/neozp/blob/main/docs/decisions.md)). Moving an existing app onto neozp is out of
  neozp's scope (told 2026-11-16): no item here plans or waits for it.
- **Sizes.** S is up to 1 day, M is 2–3 days, for one developer without AI
  help. They order the work; they don't promise dates.

## Overview

| Milestone | Goal | Needs |
|-----------|------|-------|
| [M0](#m0--foundation) | Ownership, design record, this plan, reviewed | – |
| [M1](#m1--unknowns-genx-parameters-and-the-freeze) | Every key matched; a fixture; genx gets parameters; interface frozen | M0 |
| [M2](#m2--the-generators) | `labels` and `enums`, with tests | M1 |
| [M3](#m3--an-example-and-a-large-schema) | An example app; a run on a large schema | M2 |
| [M4](#m4--v010) | Docs, the skill, `v0.1.0` | M3 |
| [M5](#m5--listings-of-views-v020) | Listings of views: a generator and a runtime package, `v0.2.0` | M4 |
| [M6](#m6--interfaces-for-ui-packages-v030) | `option.SelectOption`, `listing.Source` and `listing.Labeler`, `v0.3.0` | M5 |
| [M7](#m7--confab-iteration-1-v050) | Confab iteration 1's findings: amendment A5, `v0.5.0` | M6 |
| [M8](#m8--a-listing-that-skips-its-total-v060) | Amendment A6: `listing.Query.NoTotal`, `v0.6.0` | M7 |
| [M9](#m9--migrations-and-seeds-v070) | Amendment A7: the nested module `migrate`, its seeds and `migratetest`, `v0.7.0` | M8 |
| [M10](#m10--seeds-that-call-the-apps-functions-migratev080) | Amendment A8: `Seed.Ended`, `migrate/v0.8.0` | M9 |
| [M11](#m11--counters-per-period-counterv010) | Amendment A9: the nested module `counter`, `counter/v0.1.0` | M9 |
| [M13](#m13-names-of-tables-and-partitions) | Amendment A15: the generator `tables`, and the nested module `partition` | M9 |

## Definition of done (every work item)

1. `go test -race ./...` passes on the whole CI matrix.
2. Generated files are golden-tested with `genxtest.Render`, and a second
   run gives the same bytes.
3. Every labels file a test produces passes genx's conformance checks.
4. If the behaviour differs from interface.md, that document is amended in
   the same PR.
5. A new dependency needs an ADR.
6. Examples and tests use a toy shop, never a private app's names or
   details.

---

## M0 — Foundation

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M0.1 | Ownership delegated; `docs/ownership.md` | S | Merged |
| ☑ | M0.2 | ADR 0001 and this roadmap | S | Merged |
| ☑ | M0.3 | Cross-model review of ADR 0001 and the roadmap. Every finding becomes a change or a recorded rejection | S | Triage in [`docs/reviews/0001-design.md`](reviews/0001-design.md) merged |

## M1 — Unknowns, genx parameters and the freeze

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M1.1 | **S1: every label as a trivial generator.** On a large schema in a scratch folder, write the labels of enum values, tables, views and columns with D4's keys and D6's variables, a hard-coded prefix standing in for the parameter. Audit a real `sqlc.yaml` (`rename`, `initialisms`, enum `overrides`), its views (materialized ones included) and its SQL comments against D7–D9 | M | [ADR 0002](adr/0002-spike-s1-labels.md) with the comparison: the key set equals the expected keys, every one, and the variables match. **Kill criterion:** if a key can't be matched in jq, a producer program writes the labels, and ADR 0001 is amended |
| ☑ | M1.2 | A fixture: a public toy schema ([`testdata/shop/`](../testdata/README.md)) and the request sqlc v1.29.0 makes from it, committed under an explicit name. It covers what D4 and D9 name: duplicate, empty and punctuation-only enum values, a value that gives the same name as a numbered duplicate, an initialism in a type and in a value, digits, a view, comments (one only white space), a prefix, and no enums at all in a second fixture | S | A CI job regenerates the request with sqlc pinned at v1.29.0 (a `tool` in a nested module) and fails if it changed. sqlc needs no cgo, so the job runs on all three OSes |
| ☑ | M1.3 | **In genx: parameters for a generator** (on genx's list of what's "not in this version"). An interface amendment: the metafile declares parameters with defaults, a `use` entry sets them, every query (`units` and `out`) reads them, an unknown parameter is an error, `genx list` shows them, and `genxtest.Render` takes them. Written with this package as its first user | M | The amendment's text approved by epistemer; implemented with e2e scripts and failure messages; merged in genx |
| ☑ | M1.4 | In genx: tag the release that carries M1.3 (`v0.2.0`) | S | `go get` resolves it |
| ☑ | M1.5 | **Freeze the interface.** `docs/interface.md`: the generators, their parameters and defaults, the files they write, the keys, paths, variables and English text, the generated Go, the limits (D8, D9), and what an app writes to switch it on | M | Locked by epistemer |

## M2 — The generators

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M2.1 | `labels` generator, with the naming functions in `defs` | M | Golden files with and without a prefix, and with `dir` and `package` set; the conformance check passes. Each refusal has a test with its message, on a small request written for it: another schema, two requests, a duplicate key, path or variable, an empty name after `strip`, a Go name starting with `L10n`, a letter outside ASCII, a bad `dir` or `package` |
| ☑ | M2.2 | `enums` generator | S | Golden file; the toy schema's sqlc models, the generated labels and i18n's Go compile and vet together in a nested test module; the schema without enums writes no enums file; the same refusals as `labels` |
| ☑ | M2.3 | `i18ntest` shows a translation set on generated keys: an enum value through `Label()`, a table, a view and a column through their variables and `L10n(path)`. `Label()` is nil for a value the enum doesn't have, and right for numbered duplicates | S | Tests in the nested module |

## M3 — An example and a large schema

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M3.1 | `examples/shop`: an app with sqlc, genx, i18n and models, its manifest, and `genxtest.AssertGenerated` | M | CI green on all three OSes, with sqlc as the example's own tool and `sqlc diff` as its check (sqlc needs no cgo) |
| ☑ | M3.2 | A large schema, in a scratch folder: generate with models, compare keys and variables with the expected ones, build the models package, and time a run. Measure what committing the request costs (size, diff of a one-column change) | S | Numbers and findings in the status log and ADR 0002 or 0003; friction goes to genx's friction log |

## M4 — v0.1.0

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M4.1 | README quickstart: add models to an app on sqlc, genx and i18n | S | A newcomer can follow it |
| ☑ | M4.2 | The `models` skill in `~/.claude/skills/models/`, where epistemer keeps the other packages' skills | S | Written against the frozen interface |
| ☑ | M4.3 | Cross-model review of the release, then CHANGELOG and tag `v0.1.0` | S | Tag pushed |

## M5 — Listings of views (v0.2.0)

A page of a view's rows, searched, filtered, sorted and counted. The design
is [ADR 0005](adr/0005-view-listings.md).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M5.1 | ADR 0005 and this section, after spike S2 (sqlc's names for views, pgx v5's encoding of filter values, the search's SQL) | S | Merged |
| ☑ | M5.2 | Interface amendment A2 ([§11](interface.md#a2-listings-of-views-2026-11-15-for-v020)): the `views` generator, package `listing`, refusals and limits | S | Approved by epistemer and merged into interface.md |
| ☑ | M5.3 | Package `listing`: `Query` and `Build` | S | Unit tests of every rule of A2's §4.4 and of the SQL, on the whole CI matrix |
| ☑ | M5.4 | The `views` generator. The shop fixture gains `_view` relations (a table among them, a column named `order`), and `gentest` moves to pgx/v5 | M | Golden files, rendered twice; each refusal has a test; the generated methods run against PostgreSQL in Linux CI (search, every `Op`, sort, paging, the total, an enum filter) |
| ☑ | M5.5 | `examples/shop` lists a view; on a large schema every view gets its method, and the models package compiles | S | CI green; the numbers in ADR 0004 or a new one |
| ☑ | M5.6 | Docs, the skill, a cross-model review, CHANGELOG and tag `v0.2.0` | S | Tag pushed |

## M6 — Interfaces for UI packages (v0.3.0)

What a model layer needs from table and form packages becomes
interfaces models owns, so neozp's UI packages depend on models and not the
other way ([ADR 0006](adr/0006-interfaces-for-ui-packages.md)).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M6.1 | ADR 0006 and interface amendment A3, as epistemer decided them | S | Merged |
| ☑ | M6.2 | Package `option`; `Value()` and `All<Type>Options()` in the enums file, with A3's refusal | S | Goldens; every enum value is an `option.SelectOption` (a compile-time check in `gentest`); the refusal tested |
| ☑ | M6.3 | `listing.Source` and `listing.Labeler`; `List<Type>` takes a `Source` | S | Unit tests; the PostgreSQL test passes a `Query` and a `Source` of its own |
| ☑ | M6.4 | The example, docs, the skill, a cross-model review, CHANGELOG and tag `v0.3.0` | S | Tag pushed |

## M7 — Confab iteration 1 (v0.5.0)

Confab's findings F2, F5, F8, F15, F19 and F28, as epistemer answered them
on 2026-11-24. Amendment A5, locked the same day with every default;
A5.1's design is [ADR 0008](adr/0008-column-sets-read-any-field.md).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M7.0 | F2: `table_prefix`'s trade-off documented where it's introduced (interface §3, README) | S | Merged (#15) |
| ☑ | M7.1 | A5 drafted, locked by epistemer, and stated in interface.md and ADR 0008 | S | Locked |
| ☑ | M7.2 | `column.Field` (A5.1) and `option.Static` (A5.4) | S | Unit tests of every row of A5.1's tables, the init-time panic and a row-time one |
| ☑ | M7.3 | The enums file's text methods (A5.2), enum values' English text (A5.5), the `pgx` generator (A5.3) | M | Goldens rendered twice; the conformance check passes; each new refusal tested; `RegisterTypes` and the text methods tested against PostgreSQL |
| ☑ | M7.4 | Column sets through `column.Field`; `gentest` runs the shop's listing and column sets with sqlc's defaults and with pointers plus overrides | M | The PostgreSQL test passes on both configurations |
| ☑ | M7.5 | The example, docs, the skill, a cross-model review, CHANGELOG and tag `v0.5.0` | S | Tag pushed |

## M8 — A listing that skips its total (v0.6.0)

Amendment A6, decided by epistemer on 2026-12-02 (neozp D13): a query that
doesn't read the total can say so, and `List<Type>` skips its `count(*)`.

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M8.1 | `listing.Query.NoTotal`; the views template returns `-1` and runs no count; the example and `gentest`'s generated files regenerated | S | Unit tests of `Build`; the PostgreSQL test shows no count and a total of -1 on a page that would count and on the whole listing; goldens and `genx check` current |
| ☑ | M8.2 | Interface A6, CHANGELOG, the skill, a cross-model review and tag `v0.6.0` | S | Tag pushed |

## M9 — Migrations and seeds (v0.7.0)

epistemer decided on 2026-12-11 that models owns the migration runner, a
test kit and a seed runner, on golang-migrate (superseding neozp D12 R3).
The design is [ADR 0009](adr/0009-migrations-and-seeds.md).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M9.1 | ADR 0009 and amendment A7 ([§11](interface.md#a7-migrations-and-seeds-2026-12-11-for-v070)), reviewed | S | Locked by epistemer |
| ☑ | M9.2 | The nested module `migrate`: `Migrator` (`Up`, `To`, `Force`, `Status`, `Seed`) and `migratetest` | M | Tests against PostgreSQL: up, to, a dirty database and `Force`, a cancelled context, seeds applied once, a failing seed rolled back and unrecorded, refusals; the round trip catches a down migration that leaves a table |
| ☑ | M9.3 | gentest's shop schema and the example become migrations directories; the example gets a seed and a `migrate` command | S | `sqlc diff` shows the requests unchanged; the PostgreSQL tests use `migratetest.Pool` |
| ☑ | M9.4 | Interface A7, README, CHANGELOG, the skill, a cross-model review, tags `v0.7.0` and `migrate/v0.7.0` | S | Tags pushed |

## M10 — Seeds that call the app's functions (migrate/v0.8.0)

epistemer decided on 2026-12-11, locking A7, that a seed may call the app's
own functions (neozp D18).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M10.1 | Amendment A8 ([§11](interface.md#a8-seeds-that-call-the-apps-functions-2026-12-11-for-migratev080)) and `Seed.Ended` | S | Tests against PostgreSQL: `Ended` after the commit and after a rollback, before the next seed, never for a skipped seed, and after a failed commit |
| ☑ | M10.2 | Tag `migrate/v0.8.0` | S | The tag resolves through the module proxy |

## M11 — Counters per period (`counter/v0.1.0`)

neozp#26, decided under neozp D19 ([ADR 0010](adr/0010-counters-per-period.md),
amendment A9).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M11.1 | ADR 0010 and amendment A9 ([§4.10](interface.md#410-package-counter-a9)) | S | Merged |
| ☑ | M11.2 | The nested module `counter`: `Schema`, `Get`, `Add`, `Lock`, `Span`, `Period`, `Calendar` | S | Tests against PostgreSQL: a rolled-back event counts nothing, exact decimal sums, a limit held under twelve events at once with no row yet, opposite lock orders without deadlock, refusals |
| ☑ | M11.3 | A cross-model review, and the tag `counter/v0.1.0` | S | Tag pushed |

## M12: Column sets for reports

epistemer approved it on 2026-12-22 ([ADR 0011](adr/0011-column-sets-for-reports.md),
amendment A10).

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M12.1 | Amendment A10 ([§4.3](interface.md#43-the-views-file)): `<Query>Columns` for `:many` queries whose name ends in `Report`, in `views` and `labels` | M | Golden files; an app without a report gets the same bytes; each refusal has a test; the rows' types match sqlc's; the getters run on PostgreSQL's rows, a null sum among them |
| ☐ | M12.2 | A cross-model review, and a tag for the root module | S | Tag pushed |

## M13: Names of tables, and partitions

epistemer locked it on 2026-12-26 ([partition.md](partition.md), amendment A15),
and the order: making and closing first.

| ✓ | ID | Item | Size | Done when |
|---|----|------|------|-----------|
| ☑ | M13.1 | The generator `tables` and the package `table` ([§4.11](interface.md#411-the-tables-file-and-package-table-a15)) | S | Golden files, each refusal has a test, the names are the migrated database's |
| ☑ | M13.2 | `partition`, first half: `Schema`, `Declare`, `New`, `Work`, `MakeSince` ([§4.12](interface.md#412-package-partition-a15)) | L | Tests on PostgreSQL 16 and 18: three kinds of key, a size that changes, readers and writers that hold a lock, servers that start together, an old table adopted, each `ErrSchema` |
| ☑ | M13.3 | `partitiontest` and `partitionschema` | S | `examples/shop` uses them from the migration on |
| ☑ | M13.4 | A cross-model review, and the tags `v0.10.0`, `partition/v0.1.0` and `partition/partitionschema/v0.1.0`, on one commit | S | Tags pushed, and an app outside this repository builds with them |
| ☐ | M13.5 | Second half: leaving to a file, the proof, coming back | L | When an app has a table that needs it |

## After v0.3.0 (backlog)

1. Parameters that mirror sqlc's `rename` and `initialisms`, for apps that
   set them (D9).
2. More than one request, for apps with several databases (D8).
3. Schemas other than the default one (D8).

## Risks

| Risk | Likelihood / impact | Mitigation |
|------|---------------------|------------|
| A key can't be matched by a query | Low / high | S1 compares every key before the freeze, with a kill criterion |
| The freeze comes before the generators exist | Medium / low | S1 and the fixture (M1.1, M1.2) run every naming rule before it; what M2 still finds is an amendment, as in genx |
| genx's parameters take longer or come out different | Medium / medium | M1.3 is designed with this package as the user; the freeze waits for it |
| sqlc changes its request between versions | Low / medium | The fixture is regenerated in CI with the pinned sqlc; the domain is `sqlc.request/v1` and a new major is a new domain |
| An app's sqlc naming options give a type name the query doesn't know | Medium / low | A compile error names the type (D9); backlog item 1 |
| The committed request is large | Medium / low | Measured in M3.2; friction for genx |
