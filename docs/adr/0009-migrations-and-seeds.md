# ADR 0009: migrations and seeds

| | |
|---|---|
| Status | Accepted: the scope decided by epistemer on 2026-12-11, and amendment A7 locked by epistemer the same day with the defaults of M1–M8 |
| Date | 2026-12-11 |
| Roadmap item | M9.1 |
| Deciders | epistemer decided the scope on 2026-12-11: models owns the migration runner and a test kit, superseding neozp D12 R3; models also runs seeds; golang-migrate is the engine. Claude proposes the rest; A7 records the API for epistemer's lock |

## Context

neozp D12 R3 (2026-11-30) left migrations with the app, run by
golang-migrate as zp does. On 2026-12-11 epistemer moved them into models,
with seeds. What an app has today:

- **Confab** keeps one `db/schema.sql`. sqlc reads it, and a `migrate`
  command runs it once on an empty database, so a live database can't
  change. A `seed` command writes the organiser's password and an access
  group through auth and access (in bbolt), sets up messages, and writes
  the demo programme's rows through the app's store.
- **zp** keeps 110 golang-migrate files in `schema/`, used by sqlc as its
  schema and by golang-migrate in a `migrate` command.

Facts checked for this record:

- sqlc v1.29.0 reads a golang-migrate directory as its schema and skips
  `*.down.sql` (`internal/migrations.IsDown`). One directory serves both
  sqlc and the runner.
- golang-migrate v4.20.1 (2026-09-09) has a `database/pgx/v5` driver and
  an `io/fs` source (`source/iofs`). Its go.mod has 219 lines, because
  every driver is in one module. It needs pgx v5.9.2 or later.
- Its API has no context: `Up`, `Migrate(version)`, `Steps`, `Force` and
  `Version`, plus a `GracefulStop` channel. A failed migration leaves the
  database "dirty" at its version until `Force`.
- Its pgx/v5 driver takes a `*sql.DB` (`WithInstance`), keeps its table
  (`schema_migrations`) in the current schema, and holds an advisory lock
  keyed by database, schema and table while it runs. `Migrate(0)` looks
  for a file numbered 0, so undoing everything is `Down`. A graceful stop
  makes the call return nil, and the lock waits 15 s by default.

**Spike S3** (2026-12-11, golang-migrate v4.20.1, pgx v5.9.2, PostgreSQL
16, in a scratch folder):

| Check | Result |
|-------|--------|
| `New` (`WithInstance`) | Creates `schema_migrations` when missing, and holds one connection until `Close`. `Close` closes the `*sql.DB` from `stdlib.OpenDBFromPool`, and the pool stays usable |
| A file whose third statement fails | The whole file rolls back (PostgreSQL runs it as one implicit transaction). The database is dirty at that version, and `Migrate` and `Down` refuse it until `Force` |
| `Migrate(0)` | "no migration found for version 0"; `Down` undoes all, after which `Version` reports none |
| `ALTER TYPE … ADD VALUE 'b'` and an insert of `'b'` in one file | Refused: "unsafe use of new value" (55P04) |
| `CREATE EXTENSION IF NOT EXISTS pg_trgm` in two throwaway schemas | The extension lives in the first schema; the second fails with "operator class gin_trgm_ops does not exist". zp's migrations create `pg_trgm` |
| Eight `CREATE DATABASE` in parallel | 1.1 s in all; dropping them 0.6 s |
- models' root module requires only i18n, and every app that uses
  `option`, `listing` or `column` takes it.

## Decisions

**D1. A nested module, `github.com/epistemer/models/migrate`** (Claude).
golang-migrate's dependencies stay out of the root module. Precedent:
`i18n/i18nschema`, `auth/passkey`.

**D2. The files stay the app's**, in golang-migrate's format
(`NNNNNN_name.up.sql`, `.down.sql`) in one directory that is also sqlc's
`schema:`. models never writes or generates a migration.

**D3. The runner takes the app's pool and an `fs.FS`** (proposed in A7).
`migrate.New(pool, migrations)`: the app already has a `*pgxpool.Pool`
(as auth takes a bbolt `*DB`), and the migrations are embedded. No URL, so
no secret passes through models, and a test's pool can carry its own
`search_path`.

**D4. Seeds run once each, by name** (decided by epistemer; the shape is
proposed in A7). A seed is a name and a function over a `pgx.Tx`. The
runner applies seeds in order, each in its own transaction, and records
each name in a table. A name already recorded is skipped. Seeds run only
on a database whose migrations are current and clean.

**D5. What stays the app's** (Claude):
- Seeding auth, access or messages, which live in bbolt or behind those
  packages. models can't import them (the rule of 2026-11-16), so an app's
  `seed` command still sets up users and groups itself. models' seeds are
  SQL only. A seed's function may call the app's own sqlc queries, since
  `pgx.Tx` is a DBTX.
- Reference data that production needs. It belongs in an up-migration,
  which versions it with the schema. Seeds are for what an environment
  adds: demo data, a first organiser's row.

*Amended by A8 (2026-12-11):* epistemer decided, when locking A7, that a
seed may call the app's own functions, not only SQL (neozp D18). `Run`
hands the `pgx.Tx` to them, and the optional `Seed.Ended` runs the app's
after-commit hooks. Reference data that must pass the app's rules, such as
a ledger's system accounts, may be a seed. Seeding auth, access or
messages through models stays out: models imports none of them.

**D6. A test kit, `migrate/migratetest`** (proposed in A7):
- a database per test with every migration applied, dropped at cleanup.
  A schema per test can't isolate an extension (S3);
- an up, down, up round trip that proves every down migration works and
  leaves nothing behind;
- loading SQL fixture files into that schema.

**D7. Contexts** (Claude). The runner's methods take a context. The runner
moves one migration at a time (golang-migrate's `Steps(±1)`) and checks
the context before each, so a cancelled context stops it after the
migration in progress, and the call returns the context's error.
golang-migrate's own `GracefulStop` was the first plan; the race detector
found it racing with itself (its stop flag is read and written by two of
its goroutines) while M9.2 was being built, so the runner doesn't use it.
The release review then found that a second replica started during a
migration read the database as dirty, so `Up`, `To` and `Seed` hold one
advisory lock of the runner's own for the whole call, with the state
checks under it.

**D8. What S3 changed** (Claude). The first draft said a file isn't
wrapped in a transaction (wrong: it's atomic), that `To(0)` reaches
`Migrate(0)` (it fails), and that a test gets a schema (an extension leaks
across schemas). A7's text follows the measurements. It also covers what
the draft left open: a database newer than its files (`ErrAhead`), seeds
racing between replicas (an advisory lock), and the seeds' record after
undoing everything.

## Consequences

- interface.md gets amendment A7 once epistemer locks it. neozp gets D14,
  which supersedes D12 R3.
- An app that uses `migrate` moves to pgx v5.9.2 or later.
- Roadmap M9 builds it. gentest's shop fixture becomes a migrations
  directory, and the request must not change (`sqlc diff`).
- Confab, a follow-up in the example repo, turns `db/schema.sql` into
  `db/migrations/000001_init.*.sql`; its `migrate` and the SQL part of its
  `seed` use the runner.
