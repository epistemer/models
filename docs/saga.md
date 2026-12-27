# saga: work outside the database (design, locked)

> Status: locked by epistemer on 2026-12-26 ("Lock it"), with the choices in §9.
> The module, `github.com/epistemer/models/saga`, is not built yet. The addition
> to [jobs](https://github.com/epistemer/jobs) and the one to
> [messages](https://github.com/epistemer/messages) come first.

epistemer asked for it on 2026-12-26: an operation outside the database should
specify what to do in case of a failure. A mail belongs in jobs: it can't be
taken back, but the record in the database can be changed.

## 1. The idea

A transaction covers the app's database and nothing else. A charge at a bank, a
mail or a write to another store happens outside it, and what is done there
can't be rolled back. What can always be put right is the app's own record. So
an operation outside the database says two things, each a function that writes
in a transaction: what the record becomes once it is **done**, and what it
becomes once it has surely **failed**. Nothing here "undoes" the outside act.

One question sorts them: **may it be made twice?**

| | It may be repeated | It must not be |
|---|---|---|
| For example | a mail, a sign-out, a write that sets a value, a call to a side that honours an idempotency key | a charge at a bank that takes each call for a new one |
| After a crash or an error | make it again | ask what became of it, and never make it again |
| Whose work it is | **jobs**, with one addition (§2) | **saga**, new (§3) |

Neither is needed where the effect is in the app's own database: that is a
transaction.

## 2. It may be repeated: a job that says what a failure means

`jobspgx.Enqueue` already puts a job in the transaction of the change that
causes it, and a runner repeats it until it succeeds. One thing is missing. When
a job's attempts are spent, only a `Recorder` hears of it, outside any
transaction, so a stop at that moment leaves a record that says "being sent" for
ever. The addition, an amendment to jobs:

```go
// WhenFailed is called when a run of k's fails for good or expires, in the
// transaction that writes that outcome (pgx.Tx(ctx)): both are kept, or neither.
// State has the phase and the last error. If f fails, the run's end isn't written:
// after jobs.retry.max_backoff only f is called again, never the tasks.
func (j *Jobs) WhenFailed(k Kind, f func(ctx context.Context, r Run, s State) error)
```

It is optional, so no app changes. It covers the three ways a run ends badly:
its last attempt failed (or was `Permanent`), its attempts were found spent at
the claim, and its `NotAfter` passed. A store with no transactions calls it
first and then writes the outcome.

### Trial: a shop mails a customer their download link

```go
var LinkMail = jobs.Declare("shop.link_mail")

// 1. The page: one transaction, and ids only.
err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
	link, err := shop.AddLink(ctx, tx, order) // the record: "queued"
	if err != nil {
		return err
	}
	job := LinkMail.Job(link.Key(), jobs.At(now))
	job.NotAfter = now.Add(cfg.LinkMailWithin())
	return jobspgx.Enqueue(ctx, tx, job)
})

// 2. The job makes the link when it runs, and says how it went.
j.HandleKind(LinkMail, func(ctx context.Context, r jobs.Run) error {
	return shop.SendLink(ctx, r.Key) // makes the link, messages delivers it, the record becomes "sent"
})
j.WhenFailed(LinkMail, func(ctx context.Context, r jobs.Run, s jobs.State) error {
	return shop.LinkNotSent(ctx, r.Key, s.LastError) // the record becomes "not sent": the shop sees it, and sends another
})
```

- The page's transaction holds no mail, no link and no lock while a mail server
  answers. If it fails there is no job, so nothing was sent for a link that isn't
  on record.
- The link is a secret, and a secret never touches disk (messages' D5). The job
  carries the record's id; the link is made in memory when it runs. A repeated
  run makes another link.
- **messages needs one addition for this.** `Send` returns once a secret message
  is queued in memory, before anyone knows whether it went, and a stop loses it.
  The job has to wait for the answer: `Deliver(ctx, to, msg) error` gives a
  message to its transport once, now, and returns what the transport said, with
  the marks that exist already (`Permanent`, `RetryAfter`). The job does the
  repeating.
- What stays possible: the server stops after the mail went and before the
  record says so. The job runs again and the customer gets two mails, each with a
  link that works. For a mail that is the right side to err on.

## 3. It must not be repeated: saga

```go
package saga // import "github.com/epistemer/models/saga"

// Declared once, at package level: the name, what goes out and what comes back.
var Charge = saga.Declare[AttemptID, Receipt]("shop.charge")

// Said once, where the app is put together.
Charge.Handle(sagas, saga.Op[AttemptID, Receipt]{
	Do:     shop.charge,   // the call: made at most once, with no transaction open
	Check:  shop.askBank,  // asks what became of it, as often as it takes
	Done:   shop.paid,     // a transaction: it was done
	Failed: shop.giveBack, // a transaction: it surely was not, and never will be
})

// Used.
var charge saga.Ticket[AttemptID, Receipt]
err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
	if attempt, err = shop.hold(ctx, tx, order); err != nil { // the money is held, the attempt is there
		return err
	}
	charge, err = Charge.Begin(ctx, tx, attempt.Key(), attempt.ID) // a second try with another card is another attempt
	return err
})
if err != nil {
	return err
}
state, err := charge.Run(ctx, sagas) // the call, here and now: somebody is waiting for the answer
```

`state` is `Done`, `Failed` or `Unknown`. The app shows an unknown one as
pending, and it ends later, by itself or by staff.

### 3.1 The operation

```go
type Op[In, Out any] struct {
	Do    func(ctx context.Context, c Call, in In) (Out, error)
	Check func(ctx context.Context, c Call, in In) (Out, error) // or saga.CantAsk
	Done   func(ctx context.Context, tx pgx.Tx, in In, out Out) error
	Failed func(ctx context.Context, tx pgx.Tx, in In, why error) error

	// Optional.
	Close   func(ctx context.Context, c Call, in In) (Out, error)              // §3.3
	Unknown func(ctx context.Context, tx pgx.Tx, in In, out Out, why error) error // each time nobody knows yet: "pending"
	Within  func(ctx context.Context, in In) (time.Duration, error)            // how long Do may take; else saga.within
	Lag     func(ctx context.Context, in In) (time.Duration, error)            // how long after that the other side may still act on it; else saga.lag
	Group   func(in In) string                                                 // who is called: one that hangs holds up only its own
	Config  Config                                                             // times of its own; else the app's. Getters, read each time: admins may change them
}

// Call names the operation to the other side.
type Call struct {
	Key            string // the app's
	IdempotencyKey string // random, made by Begin, the same in Do, Check and Close
}
```

`Handle` panics when `Do`, `Check`, `Done` or `Failed` is missing: an operation
that doesn't say what a failure means stops the app at its start, not on a bad
day. `saga.CantAsk` says on purpose that there is nobody to ask.

### 3.2 Done, refused, unknown

`Do` and `Check` answer as Go functions do, and **an ordinary error means that
nobody knows**. A failure has to be said:

| Returned | It means | Then |
|---|---|---|
| `out, nil` | it was done | `Done` |
| `saga.Refused(err)` | it was surely not done and never will be: a refusal, or nothing was sent | `Failed` |
| `saga.ErrAbsent`, by `Check` | the other side has never heard of it | §3.3 |
| `saga.AskLater(d, err)` | ask again, no sooner than `d` | wait |
| `saga.StopAsking(err)` | asking again changes nothing | staff |
| any other error | unknown: a timeout, a broken line, an answer that can't be read, "pending" | ask later |

A forgotten case is therefore an operation that waits, never money given back
for something that was charged.

`Do` runs on a context of its own: a customer who closes the page ends neither the
call nor the transaction that writes its answer. An error from `Within` or `Lag` is
no answer either: `Do` isn't called, and "never heard of it" isn't believed.

**An answer is final.** Once `Do` or `Check` has said that it was done, or refused,
nobody is asked again and nothing can turn it round. `Done` may not refuse: the
thing has happened. A record that changed meanwhile (an account that was closed, a
limit that was lowered) is `Done`'s to deal with. If `Done` or `Failed` returns an
error, the row becomes `answered`, with the answer in it, and each sweep calls that
same function again with the same answer. Staff are told at once. `Refuse` of an
operation that was done is `ErrAnswered`.

### 3.3 When "never heard of it" may be believed

A side that was called a moment ago may still say that it knows nothing, and
charge a second later. So `ErrAbsent` counts as a refusal only once the call can't
be on its way any more:

- **`Lag` after the call ended**, not after it began or after the row was made.
  `Within` and `Lag` are two times: the first is how long the app waits for an
  answer, the second how long a request that it stopped waiting for may lie in a
  queue on the other side. If the other side says a longer time now than it did
  then, the longer one counts.
- Measured by time that really passed (Go's monotonic clock), not by a clock that
  can be set, neither the computer's nor the database's.
- A process knows when its own calls ended. For a row that **another process**
  called, one that died or one that still runs beside this one, it counts from when
  it first saw the row as `called`, and waits `saga.step` + `Within` + `Lag`: the
  call may only just be starting (§3.5).
- **Not for ever.** Most sides forget a request after some days, and then "never
  heard of it" says nothing. Once `saga.ask_for` has passed since the call, it isn't
  believed any more, whoever asks: the operation is stuck, and a person decides.
  A restart may lie in between, so this one time goes by the database's clock. A few
  minutes don't matter to it: an app sets it well below what the other side keeps.

Some sides can be made to promise that they never will: `Close` closes the call's
key there. Where it is given, "never heard of it" is never believed by itself:
`Close` is called after that time, and its answer counts. Where one kind calls
several sides and only some can promise it, `Close` returns `saga.ErrCantClose`
for the others, and the time alone decides. What `Close` answers:

| Returned | It means | Then |
|---|---|---|
| `out, nil` | it was done after all | `Done` |
| `saga.Refused(err)` | the key is closed, and it never will be | `Failed` |
| `saga.ErrCantClose` | this side has no closing. The row keeps it | §3.3's times decide |
| any other error | unknown | ask later |

### 3.4 What is stored, and when

One table, `sagas`, whose SQL the package ships as `counter` does
(`const Schema`), and a view, `sagas_view`, for the staff's list.

| Moment | Row | A stop right after it |
|---|---|---|
| `Begin`, in the app's transaction | `begun`: kind, key, in, the idempotency key | nothing was sent: `Failed` runs |
| just before `Do`, a transaction of its own | `called`, with when. If this can't be written, or the row isn't `begun` any more, `Do` isn't called | it may have been sent: `unknown`, and asked about |
| `Do`, `Check` or `Close` answered: one transaction with `Done` or `Failed` | `done` or `failed` | it is over |
| no clear answer, one transaction with `Unknown` | `unknown`, and when to ask next | asked again |
| `Done` or `Failed` returned an error | `answered`, with the answer | the same function, with the same answer |

A `begun` row is left alone until `saga.step` after a sweep first saw it, since its
`Run` may be about to start. If the sweep wins all the same, `Run` finds the row no
longer `begun`, makes no call and returns `Failed`.

The transaction after `Do` is tried again for `saga.step` when the database is
away. After that a log line names the operation, never what was answered, and the
answer stays in memory: this process's sweeps go on trying to write it, and ask
nobody. Only if the process stops too is the answer lost, and then `Check` is asked.

- **In** is JSON, at most 4 KiB, and best an id. A field tagged `json:"-"` is there
  for `Do` in the process that began it and is never stored: a password, say. After
  a stop it is gone, and since such an operation is never repeated, it isn't
  missed.
- **Out** is kept only while `Done` couldn't take it. It is JSON too: what may not be
  written down is tagged `json:"-"`, and `Done` has to manage without it, since it may
  get the answer back from the row.
- `(kind, key)` is unique. A second `Begin` is `ErrBegun`, so a double tap can't
  make two. The key names one try: an order that may be paid with another card after
  a refusal has a key for each attempt.

### 3.5 Asking later

`sagas.Sweep(ctx)` ends what a stop left behind and asks about what is due. The
app registers it as an `Every` job, as it does auth's `Sweep`. So saga doesn't
import jobs, and the rule that only messages does (jobs D16) stands. Groups are
asked side by side; within a group one after the other, and a group whose side
doesn't answer in time waits for the next sweep. A sweep leaves alone the calls that
its own process is making. One that waits for a slow side keeps its job running
meanwhile (§4), so an app with many sides gives it a runner of its own. The sweep
works through the pool and never in the job's transaction, which stays open and
empty: that costs a connection and holds nothing back in the database.

**Two processes.** An app runs as one, but two overlap for a moment while a new
release starts. Each change of a row is conditional on its state and made under its
lock, so two can't end one operation twice. A row says which process made its call.
Two rules keep the other one from believing "never heard of it" too soon:

- A call that would start more than `saga.step` after its row was written, by the
  calling process's monotonic clock, isn't made.
- The other process counts `saga.step` + `Within` + `Lag` from when it first saw the
  row, by its own. It saw the row after it was written, so by then the call has
  started or never will, has ended, and is no longer on its way.

Neither rule compares one clock with another. A computer that sleeps between the write and the
call isn't covered: its monotonic clock sleeps too.

### 3.6 Staff

An operation is **stuck** when it is unknown for longer than `saga.stuck_after`,
can't be asked about, has an answer that `Done` or `Failed` can't take, was said to
be unknown to the other side only after `saga.ask_for`, was done after it had been
taken for failed, or is of a kind that this release doesn't handle. A stuck one is
never deleted by `saga.retention`.
`saga.WithStuck(f)` tells the app once, in the transaction that finds it, and the
view lists them for a page.

```go
state, err := Charge.Ask(ctx, sagas, key)          // ask now; ErrTooEarly while an answer means nothing
err = Charge.Settle(ctx, tx, sagas, key, receipt)  // it was done, says a person: Done runs
err = Charge.Refuse(ctx, tx, sagas, key, why)      // it wasn't: Failed runs
state, err = Charge.Close(ctx, sagas, key)         // before a Refuse, where the operation has a Close
```

| The row is | `Ask`, `Close` | `Settle` | `Refuse` |
|---|---|---|---|
| `begun`, `called` | `ErrRunning` | `ErrRunning` | `ErrRunning` |
| `unknown` | yes | yes | once it can't happen any more |
| `answered` | `ErrAnswered` | if it was done: tries `Done` again | if it was refused: tries `Failed` again |
| `done` | `ErrOver` | `ErrOver` | `ErrOver` |
| `failed` | `Ask` only: a success found now makes it stuck | `ErrOver`: the app corrects its record itself, with its own words | `ErrOver` |

`Close` closes the key and writes that in the row. If it finds that the operation was
done, `Done` runs, as after `Ask`. If the key is closed, the row waits for `Refuse`,
so that `Failed` runs in the transaction of the person who decides.

`Settle` and `Refuse` run in the caller's transaction, with its audit line and
whatever else it decides: a statement from the other side may settle hundreds at
once. `Refuse` is `ErrTooEarly`, with the time left, while the operation may still
happen, and `ErrOpen` where its key can be closed and isn't. A person may refuse
after `saga.ask_for`: they have looked elsewhere.

### 3.7 Settings (`sagaschema`, a cfgx group)

| Key | Default | |
|---|---|---|
| `saga.within` | `30s` | how long `Do` may take, where `Op.Within` doesn't say |
| `saga.lag` | `10m` | how long after that the other side may still act on it, where `Op.Lag` doesn't say |
| `saga.within_most` | `24h` | a longer answer from `Op.Within` or `Op.Lag` is a mistake: nothing is sent |
| `saga.step` | `30s` | how long a short write is tried |
| `saga.ask_after` | `1m, 2m, 5m, 10m, 30m` | the waits between the first questions |
| `saga.ask_every`, `saga.ask_for` | `1h`, `24h` | then how often, and for how long. "Never heard of it" isn't believed later than that |
| `saga.stuck_after` | `30m` | when staff are told |
| `saga.sweep_every` | `1m` | for the app's job |
| `saga.retention` | `720h` | how long ended ones are kept |

### 3.8 One after another

There is no list of steps. What follows an operation is written where it ends:

```go
// The Failed of the operation after the charge.
func (s *Shop) couldNotShip(ctx context.Context, tx pgx.Tx, id OrderID, why error) error {
	// The charge stands at the bank. The record says "to be refunded", and the
	// refund, which its key makes safe to repeat, is a job.
	return jobspgx.Enqueue(ctx, tx, Refund.Job(id.Key(), jobs.At(now)))
}
```

- A refund is an operation of its own, with a failure of its own (`WhenFailed`:
  staff refund it by hand). It is never lost and never silently given up.
- What can't be taken back goes last: the mail is enqueued by the `Done` of the
  last operation that can fail.

**A new release** finds rows of the old one. Since a row is one operation, not a
place in a list, adding or removing a later step is only a change to `Done` or
`Failed`, which the next one to end picks up. A kind may be deleted once no row
of it is open. Until then its rows wait, staff are told, and a start logs it.
`In` may gain fields; one whose meaning changes is a new kind.

### 3.9 Tests: `sagatest`

`sagatest.Orders(t, flow)` runs an app's own flow through every order of: the
server stopping before and after each write and inside the call; the database
away; a call that is slow, breaks early, is never answered or is declined; the
clock set ahead or back; the other side raising its time; and the sweep running
at each of these points. Its other side, `sagatest.Remote`, keeps its own books
by real time. After each order the test compares the two: what was done there is
`Done` here, once; nothing given back here was done there; nothing is left open.

The rules of §§3.3 to 3.5 were tried this way on two small models, not on code. Each
rule was taken out in turn, and orders went wrong.

- One process, 20,250 orders, none wrong. Without the write before the call: 4,320;
  the computer's clock in place of real time: 453; counting from the row: 615; the
  shorter time: 810; a sweep that doesn't know which calls are running: 90;
  repeating after a stop: 8,370.
- Two processes that overlap, or one after the other, 45,600 orders, none wrong.
  The database's clock in place of the first sight of the row: 1,416; that clock's
  time without `Lag`: 2,556; `Within` in place of `Lag`: 720; a call that starts
  late: 276; believing "never heard of it" for ever: 1,248, and 2,856 if a known
  answer is asked for again as well.

Not in them: `Close`, staff, and a database that is away. The two processes stay the
first spike before building.

## 4. Why not a job

The first idea was steps on jobs' engine. Four facts of jobs speak against it for
a call that must not be repeated:

- It promises **at least once**. A run that a crash cut off runs again, so the call
  would be made twice.
- `jobs/pgx` opens the run's transaction before the task and keeps it, so a call
  that takes two minutes holds a connection and an open transaction for as long.
- A job written by `Enqueue` is seen at the next poll, 30 seconds by default. Here
  somebody is waiting for the answer.
- `jobs.concurrency` is 1 by default: one bank that hangs would hold up every other
  job.

For what may be repeated and nobody waits for, all four are right as they are.

## 5. Why in models

| Home | For | Against |
|---|---|---|
| **`models/saga`** (chosen) | epistemer named it. All it needs is the app's `pgx.Tx` and a table, exactly `models/counter`'s shape: a nested module, `const Schema`, functions over a transaction. The staff's list is a view, which models turns into a listing | models has no settings group or clock yet |
| a module of jobs | it has a clock, settings and a store suite | saga uses none of jobs' engine (§4), and an app would read "at least once" in one package's promise and "at most once" in the next |
| a repository of its own | clean | one more release, skill and CI for a small package |

The root of models stays free of it: a nested module, as `counter` and `migrate`.

## 6. A write to another store

A shop that keeps a customer in Postgres and their password in auth's own file has
no transaction over both: a password set inside a Postgres transaction that then
fails stays set. saga covers it. The transaction makes the customer as "no
password yet" and begins the operation, with the password in a `json:"-"` field;
`Do` sets it after the commit; `Check` asks auth whether there is one; `Failed`
has the customer choose again. Whether that is worth it depends on the harm: where
nothing can sign in with such a leftover, the order of the writes is enough.

## 7. What it is not

No workflow engine: no replayed code, timers, branches or parallel steps. No
exactly-once: a call is made at most once, and asked about until it is known. No
help where the other side can't be asked and its answer was lost: then a person
looks, and the package's part is that they are told.

## 8. Build order

1. `jobs.WhenFailed` and `messages.Deliver`, each with its skill: small, and of use alone. Now.
2. Spike: two overlapping processes, on PostgreSQL.
3. `models/saga`, with `sagatest` first; then `sagaschema`; then the skill.
4. A first app operation that is new, before any that works today is moved.

## 9. What epistemer decided (2026-12-26)

1. **The home:** `models/saga`, not a module of jobs.
2. **The shape:** one operation at a time, each with `Done` and `Failed`, chained
   by hand (§3.8). Not a declared list of steps, each with an `Undo` that runs in
   reverse: that reads shorter for three steps or more, but it promises an undoing
   that a sent mail or a charge doesn't have, and a release that changes the list
   has to deal with rows in the middle of the old one.
3. **Jobs that fail for good:** `jobs.WhenFailed` in the outcome's transaction, and
   `messages.Deliver`. Both add to locked interfaces and change nothing in them.

Everything else takes the default written here.

## 10. Changed after the review (2026-12-27)

Gemini Neon found three ways in which the locked text could give money back for
something that was done. The three choices of §9 stand. Changed:

1. **An answer is final** (§3.2). A `Done` that failed left the row `unknown`, so
   `Check` was asked again and could say otherwise. The state `answered` is new.
2. **Another process counts from its first sight of a row** (§§3.3, 3.5), by real
   time. It went by the database's clock and by when the row was written, which is
   too early, and a clock can be set.
3. **`Op.Lag` and `saga.lag` are new, and optional** (§§3.1, 3.3). `Within` meant both
   how long the app waits and how long the other side may still act.

**Locked by epistemer on 2026-12-27** ("Lock and go"): `Op.Lag`; the setting
`saga.lag`, 10 minutes until an admin changes it; and three errors for what staff do
(§3.6), `ErrRunning`, `ErrAnswered` and `ErrOver`.

And found on the way: "never heard of it" is not believed after `saga.ask_for`, since
the other side may have forgotten. The review's smaller points are in the text where
they belong.
