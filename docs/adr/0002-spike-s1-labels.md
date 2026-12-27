# ADR 0002: Every label from a trivial generator (spike S1)

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-14 |
| Roadmap item | M1.1 |
| Deciders | Claude, as owner. Claude ran the spike on a large schema and its queries in a scratch folder |

## Context

ADR 0001 fixes the keys (D4) and the variables (D6), with jq doing the
naming. The keys are the ones an earlier app's translations are stored
under, so they must come out exactly. Before the interface freezes, S1 had
to show that a query gets every key and variable right, not only the enums
S4 did, and that the generated Go compiles with sqlc's models. Its kill
criterion: if a key can't be matched in jq, a producer program writes the
labels.

## What was tried

The files are in [spikes/s1](../spikes/s1/README.md). A large schema and its
queries were copied to a scratch module. sqlc v1.29.0 wrote its Go models
and its request as JSON. genx `v0.1.0` then ran three generators: S1's
`labels` and `enums`, and i18n `v0.2.0`'s `labels`. The parameters were
hard-coded in `defs`, standing in for genx's.

## Results

| Check | Result |
|-------|--------|
| Keys | **All equal** to the expected ones, for every enum value, table, view and column. None missing, none extra |
| Variables | Every table and column variable is the expected one. Every enum variable is `L10n` plus sqlc's constant |
| Uniqueness | No duplicate key, path or variable |
| English text | As expected; a table's comment becomes its text (D7) |
| Compile | sqlc's models, the `Label()` methods and i18n's generated Go pass `go vet` together |
| Time | A full run, sqlc included, about 3 s warm |

The audit ADR 0001 asked for:

- With no `rename` and no `initialisms` set, sqlc's default `[id]` applies,
  as D9 assumes. An `overrides` list that maps database and column types,
  and never an enum, doesn't change a name.
- sqlc lists views with the tables, so views get labels with nothing more
  to write.
- The request is several times the size of sqlc's whole Go output for the
  same schema. M3.2 measures what committing it costs (D12).

## What a query still can't see

Nothing new beyond ADR 0001's D9, which this narrows. sqlc drops non-ASCII
characters from enum values before naming constants, and the query does the
same, so values need no refusal. Table and column names need none either:
`asciiPascal` upper-cases only ASCII, and every variable starts with `L10n`,
so it is exported whatever follows. Only an enum's own name can't be
matched, because it goes through sqlc's `StructName`, whose `strings.Title`
upper-cases any letter, and gojq has nothing but `ascii_upcase`. An enum
name with a letter outside ASCII stops the run.

## Decision

The kill criterion isn't met: trivial generators write every label. The
metafile in `spikes/s1` is the starting point for M2.1 and M2.2. The
refusal of non-ASCII names in D9 applies to enum names only.

The spike has none of ADR 0001's checks (unique keys, paths and variables,
an empty name after `strip`, Go names starting with `L10n`, the enum names
above, a second schema or request) and trims comments of ASCII white space
only. Those are M2.1's.

## Consequences

- M1.3 (parameters in genx) is the only unknown left before the
  generators; M2.1 adds the checks.
- Translations stored under the same keys carry over to an app on models
  unchanged.
