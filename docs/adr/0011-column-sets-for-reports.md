# ADR 0011: a column set for every report

| | |
|---|---|
| Status | Accepted by epistemer on 2026-12-22 |
| Date | 2026-12-22 |
| Roadmap item | M12.1; amendment A10 |
| Deciders | epistemer approved the design on 2026-12-22; Claude proposed it, and decided what building it raised (below) |

## Context

`views` writes a listing and a column set for each relation whose name ends
in `_view` (ADR 0005, ADR 0007), so a page declares a table and names no
column by hand. A report doesn't fit: it adds up over dates that are asked
for, and a view takes no parameters. It is a sqlc query, for which models
wrote nothing. Apps then write a report's columns by hand, each name, label,
kind and getter, which is what column sets exist to remove.

sqlc's request holds every query with its columns: name, SQL type, whether
it can be null, and the table it comes from. That is what a view's set is
made from. What differs is the row's Go type. A view's is always its own
struct; a query's is `<Query>Row`, a table's struct, or a bare value.

## Options

1. **By the query's name**: a `:many` query whose name ends in `Report`.
   The rule views already have (`_view`), with nothing more to write.
   *Cost:* an app may already have such a query, which becomes a report when
   it upgrades (interface §11, A10).
2. **A directive in the query's comment**, such as `-- models:columns`.
   Nothing happens to an app that doesn't ask. *Cost:* a magic string that no
   compiler checks: a typo writes nothing, without a word. And sqlc copies
   the comment into the method's Go documentation.
3. **A list in genx.yaml**, `reports: [RevenueReport]`. Explicit too.
   *Cost:* the query's name written twice, and a parameter to keep in step
   with the queries.
4. **Columns written by hand**, as now. *Cost:* what ADR 0007 rules out for
   views.

## Decision

Option 1, in the `views` generator, with no parameter. A report gets
`<Query>Columns`, the shape of a view's set, from the code that decides a
view's kinds. It gets no listing, since it runs its own query. Its labels are
those of a relation named after the query in snake case.

- **The row's type follows sqlc v1.29.0's rule**, read from its source: the
  first struct whose fields have the columns' names, Go types and table, else
  `<Query>Row`. A struct is named after its table's singular, so the metafile
  holds jinzhu/inflection's singular rules. They gave the library's answer
  for each of 60,739 names tried, in several spellings.
- **What can't be matched is refused** (Principle 4, interface §6), with a
  message that names the query and says what to do.

Decided while building it:

- **The refusals are `views`' own**, and `labels` leaves a refused report out.
  A generator can't see which others an app runs, and an app without `views`
  shouldn't stop on a query it never meant as a report.
- **When sqlc's options decide the row's type, the report is refused.** With
  an outer join on every column of a table whose columns are all `numeric`
  or `date`, sqlc reuses the table's struct with its defaults, and writes
  `<Query>Row` with an override. The request doesn't say which.
- **The query's comment isn't its title.** sqlc makes it the method's
  documentation, so it speaks to developers. People change the title in the
  running app, as any label.

## Consequences

- A page can declare a report's table as it declares a view's.
- An upgrade can stop a run that worked, when an app has a `:many` query
  whose name ends in `Report` and that §6 refuses. The way out is one rename.
  The alternative was to skip such a query without a word, or with a comment
  in the generated file. Nobody would then learn why a new report has no
  columns, and Principle 4 rules it out.
- sqlc types an expression by rules of its own when its config names no
  database: `sum` is `bigint`, `max` has no type, a cast is NOT NULL. Column
  sets take what sqlc gives, so a report casts its sums. Interface §4.3 and §7
  say so. With a `database:` in `sqlc.yaml`, sqlc asks PostgreSQL and gets
  the types right, though it still calls a sum NOT NULL.
- The singular rules are a copy of a library's. sqlc pins that library, and a
  difference shows as a compile error, `undefined: <Type>`.
- Interface §4.3, §5, §6 and §7 change (A10).
