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
var attempt shop.Attempt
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
call nor the transaction that writes its answer. That context ends `Within` after
the start, and `Do` sends nothing once it has ended. saga can't enforce that, and
the times of §3.3 depend on it. Go's HTTP client and pgx both keep to it. An error from `Within` or `Lag` is
no answer either: `Do` isn't called, and "never heard of it" isn't believed.

**An answer is final.** Once `Do`, `Check` or `Close` has said that it was done, or refused,
nobody is asked again and nothing can turn it round. `Done` may not refuse: the
thing has happened. A record that changed meanwhile (an account that was closed, a
limit that was lowered) is `Done`'s to deal with. If `Done` or `Failed` returns an
error, the row becomes `answered`, with the answer in it, and each sweep calls that
same function again with the same answer. Staff are told at once. `Refuse` of an
operation that was done is `ErrAnswered`.

### 3.3 When "never heard of it" may be believed

A side that was called a moment ago may still say that it knows nothing, and
charge a second later. A side that was called long ago may have forgotten. So one
rule decides for every row, whoever asks and whichever process made the call:

> `ErrAbsent` is believed only if the question was **sent** after the last moment
> at which the call could still act, and its answer **came** before the first moment
> at which the other side may have forgotten.

Two answers are made from not finding the call: `ErrAbsent`, and `Close`'s
`Refused`, which closes a key that the other side doesn't know. A side that has
forgotten a charge gives both. So the second half of the rule holds for `Close`
too. The first half it doesn't need, since the call can't act on a closed key.

Nothing here is instant: a commit is acknowledged later than it is made, a question
travels, and an admin changes a setting in between. So each moment is read on the
side that can only make saga wait longer:

| Moment | Read | Because |
|---|---|---|
| the call's mark, by the process that will call | **before** it sends the write of `called` | the row can be seen before that process hears that it was written |
| the call starts | no later than mark + step, or never | |
| the call ends | when `Do` has returned; for another process no later than start + `Within`, as `Do`'s context does | |
| the other side acts | no later than end + `Lag` | a request that the app stopped waiting for may lie in a queue there |
| another process's first sight | **after** it has read the row as `called` or a later state, never as `begun` | by then the mark is behind it |
| the question | **before** `Check` or `Close` is called | "never heard of it" is as old as the question: the charge may be made while the answer travels |
| too old | when the answer **came**, `saga.ask_for` after the call | the other side may have forgotten while the question travelled. `Close` isn't called at all after it |

From it follow the two waits before a question whose "never heard of it" counts:

- **Its own call:** `Lag` after `Do` returned.
- **A row that another process called,** one that died or one that still runs beside
  this one: step + `Within` + `Lag` after its own first sight of the row. A new
  process starts that wait anew.

And three rules on the times themselves:

- **The times that were promised are in the row.** The write of `called` stores step,
  `Within` and `Lag` as they were for this call, and the calling process keeps to the
  stored ones. Whoever waits takes, for each of the three, the longer of the stored
  one and today's. So neither an admin who lowers a setting nor a release with
  shorter times makes "never heard of it" count sooner for a call that is out.
- The waits are real time (Go's monotonic clock), never a clock that can be set, and
  no reading of one process's clock is compared with another's.
- `saga.ask_for` has to survive a restart, so it goes by the database's clock. A
  process that has seen the row for longer than that, or finds the call in the
  future, doesn't believe the answer either. An app sets it well below what the other
  side keeps, so that a few minutes don't matter. After it the operation is stuck,
  whatever `saga.stuck_after` says, and a person decides.

"It was done", by whoever says it, and a refusal by `Do` or `Check` count whenever
they come: the other side found the call. A side that calls an unknown key "refused"
has to be read as `ErrAbsent`.

Some sides can be made to promise that they never will: `Close` closes the call's
key there. Where it is given, "never heard of it" is never believed by itself:
`Close` is called after that time, and its answer counts. Where one kind calls
several sides and only some can promise it, `Close` returns `saga.ErrCantClose`
for the others, and the time alone decides. What `Close` answers:

| Returned | It means | Then |
|---|---|---|
| `out, nil` | it was done after all | `Done` |
| `saga.Refused(err)`, before `saga.ask_for` | the key is closed, and it never will be | `Failed` |
| `saga.Refused(err)`, later | it may have been done and forgotten | stuck, a person decides |
| `saga.ErrCantClose` | this side has no closing. The row keeps it | §3.3's times decide |
| any other error | unknown | ask later |

### 3.4 What is stored, and when

One table, `sagas`, whose SQL the package ships as `counter` does
(`const Schema`), and a view, `sagas_view`, for the staff's list.

| Moment | Row | A stop right after it |
|---|---|---|
| `Begin`, in the app's transaction | `begun`: kind, key, in, the idempotency key | nothing was sent: `Failed` runs |
| just before `Do`, a transaction of its own | `called`, with when, and the step, `Within` and `Lag` of this call (§3.3). If this can't be written, or the row isn't `begun` any more, `Do` isn't called | it may have been sent: `unknown`, and asked about |
| `Do`, `Check` or `Close` answered: one transaction with `Done` or `Failed` | `done` or `failed` | it is over |
| no clear answer, one transaction with `Unknown` | `unknown`, and when to ask next | asked again |
| `Done` or `Failed` returned an error | `answered`, with the answer | the same function, with the same answer |

A `begun` row is left alone until `saga.step` after a sweep first saw it, since its
`Run` may be about to start. If the sweep wins all the same, `Run` finds the row no
longer `begun`, makes no call and returns the state that the row has, `Unknown` for
`answered`.

The transaction after `Do` is tried again for `saga.step` when the database is
away. After that `Run` returns `Unknown`, a log line names the operation, never what
was answered, and the answer stays in memory: this process's sweeps go on trying to
write it, and ask nobody. This is for "it was done" and "it was refused". Where `Do`
gave no clear answer only the time at which it returned is kept, for `Lag` (§3.3),
and `Check` is asked. Each of these writes goes over `called` and over an `unknown`
that another process wrote meanwhile. "It was done" that finds the row `failed`
makes it stuck, and is never dropped. Only if the process stops too is the answer lost, and then `Check` is asked.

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
lock, so two can't end one operation twice. A row says which process made its call (an
id made anew at each start), and §3.3 says how long the other one waits. A computer that sleeps between the mark
and the call isn't covered: its monotonic clock sleeps too.

### 3.6 Staff

**No row stays open with nobody told.** Each sweep looks at every row that hasn't
ended, whatever else it does with it: also one whose key is closed, one that isn't
to be asked again for a day, and one of a kind that it can't handle.

An operation is **stuck** when it is unknown for longer than `saga.stuck_after`,
can't be asked about, has an answer that `Done` or `Failed` can't take, is still
unknown after `saga.ask_for`, was done after it had been
taken for failed, or is of a kind that this release doesn't handle. A stuck one is
never deleted by `saga.retention`.
`saga.WithStuck(f)` tells the app once, in the transaction that finds it, and the
view lists them for a page.

```go
state, err := Charge.Ask(ctx, sagas, key)          // ask now; ErrTooEarly where "never heard of it" doesn't count yet
err = Charge.Settle(ctx, tx, sagas, key, receipt)  // it was done, says a person: Done runs
err = Charge.Refuse(ctx, tx, sagas, key, why)      // it wasn't: Failed runs
state, err = Charge.Close(ctx, sagas, key)         // before a Refuse, where the operation has a Close
```

| The row is | `Ask`, `Close` | `Settle` | `Refuse` |
|---|---|---|---|
| `begun`, `called` | `ErrRunning` | `ErrRunning` | `ErrRunning` |
| `unknown` | yes | yes | once it can't happen any more |
| `unknown`, its key closed | `ErrAnswered` | `ErrAnswered` | yes |
| `answered`: done | `ErrAnswered` | tries `Done` again, with the stored answer | `ErrAnswered` |
| `answered`: refused | `ErrAnswered` | `ErrAnswered` | tries `Failed` again |
| `done` | `ErrOver` | `ErrOver` | `ErrOver` |
| `failed` | `Ask` only: a success found now makes it stuck | `ErrOver`: the app corrects its record itself, with its own words | `ErrOver` |

`Close` closes the key and writes that in the row. If it finds that the operation was
done, `Done` runs, as after `Ask`. If the key is closed, sweeps ask nothing more and
the row waits for `Refuse`, so that `Failed` runs in the transaction of the person who
decides. Until then it becomes stuck in time as any other unknown one. Without an
`Op.Close`, and after `saga.ask_for`, `Close` calls nobody and is `ErrCantClose`.

`Settle` and `Refuse` run in the caller's transaction, with its audit line and
whatever else it decides: a statement from the other side may settle hundreds at
once. `Refuse` is `ErrTooEarly`, with the time left, while the operation may still
happen (§3.3's wait), and `ErrOpen` where its key can be closed and isn't. After
`saga.ask_for` there is no `ErrOpen`: a key can't be closed any more, and the person
has looked elsewhere. The wait holds even then.

### 3.7 Settings (`sagaschema`, a cfgx group)

| Key | Default | |
|---|---|---|
| `saga.within` | `30s` | how long `Do` may take, where `Op.Within` doesn't say |
| `saga.lag` | `10m` | how long after that the other side may still act on it, where `Op.Lag` doesn't say |
| `saga.within_most` | `24h` | a longer answer from `Op.Within` or `Op.Lag` is a mistake, and so is a `Within` of zero or a negative time: nothing is sent |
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
at each of these points. Between any two of them time passes: a commit is
acknowledged late, a question and its answer travel, a setting is lowered. Its other side, `sagatest.Remote`, keeps its own books
by real time. After each order the test compares the two: what was done there is
`Done` here, once; nothing given back here was done there; nothing is left open that staff weren't told of.

The rules of §§3.3 to 3.6 were tried this way on four small models, not on code.
Each rule was taken out in turn, and orders went wrong.

- One process, 20,250 orders, none wrong. Without the write before the call: 4,320;
  the computer's clock in place of real time: 453; counting from the row: 615; the
  shorter time: 810; a sweep that doesn't know which calls are running: 90;
  repeating after a stop: 8,370.
- Two processes that overlap, or one after the other, 45,600 orders, none wrong.
  The database's clock in place of the first sight of the row: 1,416; that clock's
  time without `Lag`: 2,556; `Within` in place of `Lag`: 720; a call that starts
  late: 276; believing "never heard of it" for ever: 1,248, and 2,856 if a known
  answer is asked for again as well.

- Nothing is instant, 552,960 orders, none wrong. The question's time taken when its answer
  comes: 24,570; `saga.ask_for` looked at when the question is sent: 15,840; today's
  settings alone: 16,616; the mark taken once the write is acknowledged: 19,320; the
  first sight counted from `begun`: 660.

- `Close`, staff, and an other side that forgets, 64,800 orders, none wrong. A
  closed key believed however late: 7,720; no word to staff about a closed key: 519;
  none until the row is asked again: 14,339.

Not in them: a database that is away, and all of these at once. The two processes
stay the first spike before building.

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

### The second look (2026-12-27)

Three more orders gave money back for a charge that was made. No part of the API
changed for them.

- **What they were:** a "never heard of it" that was sent before the end of `Lag` and
  came after it; a setting lowered while a call was out; and a mark or a first sight
  read at a moment that made the wait too short.
- **What changed:** they were one mistake. The text named times and not whose clock
  reads them, or when. §3.3 is now one rule with a table of its moments, and the row
  stores the times that its call was promised.
- **How they got in, and why nothing caught them:** the two models were written from
  the text by the one who wrote it. In both a commit, a question and its answer took
  no time and the settings never changed, so where the text was silent the model
  filled in the right moment without anyone noticing. The third model gives each step
  a length, and `sagatest` has to do the same (§3.9).

### The third look (2026-12-28)

Two more, both in the parts that no model had yet. The API didn't change.

- **`Close` could close a key that the other side had forgotten,** and that counted
  as "it never will be", though the charge was made. The rule of §3.3 named the
  answer `ErrAbsent` and not what makes it weak: that it comes from not finding the
  call. It now holds for both answers of that kind.
- **A row whose key staff had closed was left alone by the sweeps,** also by the part
  that tells staff. If the person stopped there, nobody heard of it. Telling is now
  apart from asking, and covers every row that hasn't ended.
- **How they got in, and why nothing caught them:** the text said that `Close` and
  staff weren't in the models, and nobody made the model. The fourth has them, and
  checks "somebody was told" as well as the money.
