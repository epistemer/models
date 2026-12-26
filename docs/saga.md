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
// State has the phase and the last error. An error from f leaves the job as it
// was, and it is tried again after jobs.retry.max_backoff.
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
var Charge = saga.Declare[OrderID, Receipt]("shop.charge")

// Said once, where the app is put together.
Charge.Handle(sagas, saga.Op[OrderID, Receipt]{
	Do:     shop.charge,   // the call: made at most once, with no transaction open
	Check:  shop.askBank,  // asks what became of it, as often as it takes
	Done:   shop.paid,     // a transaction: it was done
	Failed: shop.giveBack, // a transaction: it surely was not, and never will be
})

// Used.
var charge saga.Ticket[OrderID, Receipt]
err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) (err error) {
	if err = shop.hold(ctx, tx, order); err != nil { // the money is held, the order is there
		return err
	}
	charge, err = Charge.Begin(ctx, tx, order.Key(), order.ID)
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
	Group   func(in In) string                                                 // who is called: one that hangs holds up only its own
	Config  Config                                                             // times of its own; else the app's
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

`Done` may not refuse: the thing has happened. A record that changed meanwhile
(an account that was closed, a limit that was lowered) is `Done`'s to deal with.
If it returns an error, the answer is kept in the row, and the next sweep asks
`Check` again and tries once more; staff are told at once.

### 3.3 When "never heard of it" may be believed

A side that was called a moment ago may still say that it knows nothing, and
charge a second later. So `ErrAbsent` counts as a refusal only once the call can't
be on its way any more:

- `Within` after the call **ended**, not after it began or after the row was
  made. If the other side says a longer time now than it did then, the longer
  one counts.
- Measured by time that really passed (Go's monotonic clock), not by the
  computer's clock, which can be set.
- After a restart nobody remembers when a call ended, but every one began before
  the server did, so the time is counted from the start.

Some sides can be made to promise that they never will: `Close` closes the call's
key there. Where it is given, "never heard of it" is never believed by itself:
`Close` is called after that time, and its answer counts. Where one kind calls
several sides and only some can promise it, `Close` returns `saga.ErrCantClose`
for the others, and the time alone decides.

### 3.4 What is stored, and when

One table, `sagas`, whose SQL the package ships as `counter` does
(`const Schema`), and a view for the staff's list.

| Moment | Row | A stop right after it |
|---|---|---|
| `Begin`, in the app's transaction | `begun`: kind, key, in, the idempotency key | nothing was sent: `Failed` runs |
| just before `Do`, a transaction of its own | `called`, with when and by when it must be over. If this can't be written, or the row isn't `begun` any more, `Do` isn't called | it may have been sent: `unknown`, and asked about |
| `Do` or `Check` answered: one transaction with `Done` or `Failed` | `done` or `failed` | it is over |
| no clear answer, one transaction with `Unknown` | `unknown`, and when to ask next | asked again |
| `Done` returned an error | `unknown`, with the answer kept | tried again |

The transaction after `Do` is tried again for `saga.step` when the database is
away. After that a log line names the operation, never what was answered.

- **In** is JSON, at most 4 KiB, and best an id. A field tagged `json:"-"` is there
  for `Do` in the process that began it and is never stored: a password, say. After
  a stop it is gone, and since such an operation is never repeated, it isn't
  missed.
- **Out** is kept only while `Done` couldn't take it. Its own `MarshalJSON` leaves
  out what may not be written down.
- `(kind, key)` is unique. A second `Begin` is `ErrBegun`, so a double tap can't
  make two.

### 3.5 Asking later

`sagas.Sweep(ctx)` ends what a stop left behind and asks about what is due. The
app registers it as an `Every` job, as it does auth's `Sweep`. So saga doesn't
import jobs, and the rule that only messages does (jobs D16) stands. Groups are
asked side by side; within a group one after the other, and a group whose side
doesn't answer in time waits for the next sweep. A sweep that waits for a slow
side keeps its job running meanwhile (§4), so an app with many sides gives it a
runner of its own.

**Two processes.** An app runs as one, but two overlap for a moment while a new
release starts. Each change of a row is conditional on its state and made under
its lock, so two can't end one operation twice. A row says which process made
its call. For another process's row the database's clock decides, by the time
written before the call, and a call that starts more than `saga.step` after that
time was written isn't made.

### 3.6 Staff

An operation is **stuck** when it is unknown for longer than `saga.stuck_after`,
can't be asked about, has an answer that `Done` can't take, was done after it had
been taken for failed, or is of a kind that this release doesn't handle.
`saga.WithStuck(f)` tells the app once, in the transaction that finds it, and the
view lists them for a page.

```go
state, err := Charge.Ask(ctx, sagas, key)          // ask now; ErrTooEarly while an answer means nothing
err = Charge.Settle(ctx, tx, sagas, key, receipt)  // it was done, says a person: Done runs
err = Charge.Refuse(ctx, tx, sagas, key, why)      // it wasn't: Failed runs
state, err = Charge.Close(ctx, sagas, key)         // before a Refuse, where the operation has a Close
```

`Settle` and `Refuse` run in the caller's transaction, with its audit line and
whatever else it decides: a statement from the other side may settle hundreds at
once. `Refuse` is `ErrTooEarly`, with the time left, while the operation may still
happen, and `ErrOpen` where its key can be closed and isn't.

### 3.7 Settings (`sagaschema`, a cfgx group)

| Key | Default | |
|---|---|---|
| `saga.within` | `30s` | how long `Do` may take, where `Op.Within` doesn't say |
| `saga.within_most` | `24h` | a longer answer from `Op.Within` is a mistake: nothing is sent |
| `saga.step` | `30s` | how long a short write is tried |
| `saga.ask_after` | `1m, 2m, 5m, 10m, 30m` | the waits between the first questions |
| `saga.ask_every`, `saga.ask_for` | `1h`, `24h` | then how often, and for how long |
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

The rules of §§3.3 and 3.4 were tried this way on a small model, not on code: 20,250
orders, one process, none wrong. Taking a rule out went wrong each time: the
write before the call (4,320 orders), the computer's clock in place of real time
(453), counting from the row (615), the shorter time (810), a sweep that doesn't
know which calls are running (90), and repeating after a stop (8,370). The rule for
a late start in §3.5 changed nothing there, since it is for two processes, which
the model doesn't have. Nor has it `Close`, staff, or a database that is away. The
two processes are the first spike before building.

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
