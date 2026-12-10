# Review 0017: migrations and seeds, the design (M9.1)

| | |
|---|---|
| Date | 2026-12-11 |
| Reviewer | **Not cross-family.** Every Gemini model, and Claude through agy, was cooling down for about 70 hours, so the session's advisor (a stronger Claude model that saw the whole session) reviewed the first draft. M9's release review goes to a Gemini model once one is free |
| Under review | ADR 0009 and the first draft of A7 |
| Triage | Claude, as owner; every claim about golang-migrate was checked in spike S3 |

| # | Finding | Outcome |
|---|---------|---------|
| 1 | Seeds survive a down: `To(0)`, `Up`, `Seed` would skip every seed while their tables are empty (zp's `refresh-migrate` does this) | **Accepted.** `To(ctx, 0)` empties the record; choice M7 |
| 2 | `To(ctx, 0)` may reach `Migrate(0)`, which looks for a file numbered 0 | **Confirmed in S3.** `To(0)` is `Down` |
| 3 | A file is probably atomic, and an enum value can't be used in the file that adds it | **Confirmed in S3.** Both are in the text; the enum case is a limit |
| 4 | Concurrent `Seed` is unprotected | **Accepted.** An advisory lock for the whole call; the name is recorded in the seed's transaction |
| 5 | A throwaway schema doesn't isolate extensions | **Confirmed in S3** (`pg_trgm`, which zp uses). A database per test; choice M8 |
| 6 | Check M1 against what apps hold; `New` writes and holds a connection; `Close` and the pool | **Checked.** Confab's store holds a `*pgxpool.Pool`; `New` creates `schema_migrations` and holds one connection; the pool survives `Close`. `New` takes a context |
| 7 | A second replica's lock wait; a database newer than its files; `GracefulStop` returns nil | **Accepted.** The context's deadline (else 15 s), `ErrAhead`, and the context's error |
