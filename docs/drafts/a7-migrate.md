# Draft: amendment A7, migrations and seeds

> Status: **draft, for epistemer's lock** (roadmap M9.1). The why, and spike
> S3's measurements, are in [ADR 0009](../adr/0009-migrations-and-seeds.md).
> Each choice marked **M1–M8** has a default, and the default is what this
> text says. Once it is locked, the text goes into
> [interface.md](../interface.md) and this file is deleted.

A7 adds a nested module. It changes nothing an app on v0.6.0 writes or
gets: an app that doesn't import `migrate` sees no change.

## Changes to existing sections

- **§0** gets a row: D11 | Migrations and seeds | the nested module
  `github.com/epistemer/models/migrate` runs an app's golang-migrate files
  and its seeds, and `migrate/migratetest` tests them (§4.8, §4.9).
- **§2** gets a fifth thing an app may write, **its migrations**: files
  named `NNNNNN_name.up.sql` and `.down.sql` (golang-migrate's names, six
  digits) in one directory, which is also sqlc's `schema:`:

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

## New §4.8 Package migrate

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
func (m *Migrator) Up(ctx context.Context) error

// To migrates up or down to version; 0 undoes every migration.
func (m *Migrator) To(ctx context.Context, version uint) error

// Force records version as applied and clean without running anything:
// the way out of a dirty database once it was repaired by hand. 0 records
// that no migration is applied.
func (m *Migrator) Force(ctx context.Context, version uint) error

// Status reports the applied version, whether a failed migration left it
// dirty, and the newest version in the files.
func (m *Migrator) Status(ctx context.Context) (Status, error)

type Status struct {
	Version uint // 0: none applied
	Dirty   bool
	Latest  uint // the newest version in the files
}

// Current reports a clean database at Latest.
func (s Status) Current() bool

// Seed applies each seed not yet recorded, in order, each in its own
// transaction, and records its name in that transaction. (M2–M4)
func (m *Migrator) Seed(ctx context.Context, seeds ...Seed) error

// Seed is SQL data an environment adds once: demo rows, a first
// organiser. Run may use the app's sqlc queries: a pgx.Tx is their DBTX. (M3)
type Seed struct {
	Name string // permanent: renaming a seed runs it again
	Run  func(ctx context.Context, tx pgx.Tx) error
}

// Close gives back the connection New held; the pool stays the app's.
func (m *Migrator) Close() error

var (
	ErrDirty      = errors.New("migrate: the database is dirty")
	ErrAhead      = errors.New("migrate: the database is newer than the files")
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
- **Waiting and stopping.** A call waits for the lock until the context's
  deadline, or 15 s without one (golang-migrate's default). A cancelled
  context stops the run after the migration in progress (`GracefulStop`),
  and the call returns the context's error, never nil.

**Seeds:**

- The record is `schema_seeds(name text PRIMARY KEY, applied_at timestamptz NOT NULL)`
  in the pool's current schema. It is created by the first `Seed` call
  (M2).
- `Seed` holds a PostgreSQL advisory lock for the whole call. A second
  runner, such as a second replica starting, waits for it, then skips what
  the first one recorded.
- A name already recorded is skipped. An empty name, or one name given
  twice in a call, is refused before anything runs.
- Each seed's name is inserted and its `Run` called in one transaction. A
  failing `Run` rolls back both and stops the call; the seeds before it
  stay applied and recorded.
- `Seed` refuses (`ErrNotCurrent`) unless `Status().Current()`, so a seed
  never writes into an old schema (M4).
- **Undoing:** `To(ctx, 0)` also empties `schema_seeds`, since every seeded
  row is gone with the tables. A partial `To` keeps the record, so a seed
  whose rows a down migration removed runs again only after `To(ctx, 0)`.
  Write seeds to be safe to run again (`ON CONFLICT DO NOTHING`) (M7).

`migrate` has no text a person sees, so it writes no labels.

## New §4.9 Package migratetest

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

## Additions to §7 Limits

| Case | Effect |
|------|--------|
| Migrations in another format (goose, Atlas, one `schema.sql`) | Not read; rename them to golang-migrate's names |
| Another engine | `migrate` runs on PostgreSQL only, as `views` does |
| An enum value added and used in one file | PostgreSQL refuses it (55P04); use it in a later file |
| A seed that writes outside its transaction (bbolt, auth, a mail) | Not rolled back with it; keep seeds SQL only (ADR 0009, D5) |
| A test role without CREATEDB | `migratetest` fails the test and says so |

## §10 for this amendment

A new nested module is an amendment and a minor version: models `v0.7.0`,
and the module's first tag, `migrate/v0.7.0`.

## Choices, each with its default

| | Choice | Default (this text) | Alternative |
|---|---|---|---|
| M1 | How `New` reaches the database | The app's `*pgxpool.Pool`, as Confab's store holds | A getter interface for a URL, as cfgx libraries take settings (models would open its own connection, and see the URL) |
| M2 | The seeds' table | `schema_seeds`, next to golang-migrate's `schema_migrations` | `models_seeds` |
| M3 | A seed's shape | A struct, `Seed{Name, Run}` | An interface, `Name()` and `Seed(ctx, tx)`, for seeds that carry state |
| M4 | Seeding a database that isn't current | Refused (`ErrNotCurrent`) | Allowed |
| M5 | How tests find the server | A `url` argument; skipped when `""` | A fixed environment variable that `migratetest` reads |
| M6 | `To(ctx, 0)` outside tests | Allowed, as golang-migrate allows it | Refused |
| M7 | What undoing does to the seeds' record | `To(ctx, 0)` empties it; a partial `To` keeps it | Record each seed's version and forget those above the target, which risks duplicate rows when a seed's tables survived |
| M8 | Test isolation | A database per test (needs CREATEDB) | A schema per test, with `public` on the `search_path` and extensions created `WITH SCHEMA public` |
