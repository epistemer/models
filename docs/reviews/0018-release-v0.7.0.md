# Review 0018: the release, v0.7.0 and migrate/v0.7.0 (M9.4)

| | |
|---|---|
| Date | 2026-12-11 |
| Reviewer | **Not cross-family.** Every Gemini model, and Claude through agy, was still cooling down (about 70 hours), so the session's advisor reviewed the release. A Gemini review is a follow-up on the board |
| Under review | The `migrate` module, gentest and the example on migrations, CI, interface A7 as built |
| Triage | Claude, as owner |

| # | Finding | Outcome |
|---|---------|---------|
| 1 | Two runners at once: the state checks ran outside golang-migrate's lock, so a second replica would see a migration in progress as a dirty database, or lose its last step | **Confirmed** by a new test, `TestReplicas` (replica 1: `ErrDirty`). Fixed: one advisory lock of the runner's own around `Up`, `To` and `Seed`; the test passes |
| 2 | The promised Gemini review didn't happen | **Recorded** here, in the status log and as a board follow-up; tagged anyway under the rule never to wait for a quota |
| 3 | List A7's changes after the lock | **Done** in §11 |
| 4 | After tagging, check the tag resolves and the root module's dependencies are unchanged | **Done** after the tag (status log) |
