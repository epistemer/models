// Package counter keeps a count and a sum for each subject, name and period
// in the app's PostgreSQL database, read and changed in the transaction of
// the event that feeds it (amendment A9, ADR 0010).
//
// A limit such as "at most N transfers, or this much money, per day" needs
// both figures for the current period. Because Add runs in the caller's
// transaction, an event that rolls back never counts. To check a limit
// safely when two events arrive together, take the counter's lock first:
//
//	v, err := counter.Lock(ctx, tx, key) // waits for any other holder
//	if v[0].Count+1 > limit {
//		return ErrOverLimit
//	}
//	err = counter.Add(ctx, tx, key, 1, amount)
//
// Without Lock, two transactions can both read the old figure, both pass,
// and both add. A plain SELECT ... FOR UPDATE isn't enough on its own: a
// counter that was never fed has no row to lock. An app that already holds
// another lock that every writer of the counter takes, such as the row of
// the subject's balance, may rely on that one instead.
package counter

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/shopspring/decimal"
)

// Schema creates the table counters. An app copies it into a migration of
// its own; the package runs no DDL. Amounts are numeric, so a sum stays
// exact; the period is the text Period.String gives.
const Schema = `create table counters (
    subject_type text    not null check (subject_type <> ''),
    subject_id   text    not null,
    name         text    not null check (name <> ''),
    period       text    not null check (period ~ '^[0-9]{4}-[0-9]{2}(-[0-9]{2})?$'),
    count        bigint  not null default 0,
    amount       numeric not null default 0,
    primary key (subject_type, subject_id, name, period)
);
`

// Subject is what a counter counts for: "merchant" and "42". Ids are text,
// so an app with bigint ids and one with string ids share the table.
type Subject struct{ Type, ID string }

// Key names one counter: a subject, the counter's name and a period.
type Key struct {
	Subject Subject
	Name    string // "payments", "transfers:7"
	Period  Period
}

// Value is a counter's count and sum. A counter that was never fed is zero.
type Value struct {
	Count  int64
	Amount decimal.Decimal
}

// ErrKey is returned for a key with no subject type, no name or no period.
var ErrKey = errors.New("counter: incomplete key")

func (k Key) check() error {
	switch {
	case k.Subject.Type == "":
		return fmt.Errorf("%w: no subject type", ErrKey)
	case k.Name == "":
		return fmt.Errorf("%w: no name", ErrKey)
	case k.Period.IsZero():
		return fmt.Errorf("%w: no period", ErrKey)
	}
	return nil
}

// Get reads a counter in the caller's transaction.
func Get(ctx context.Context, tx pgx.Tx, k Key) (Value, error) {
	if err := k.check(); err != nil {
		return Value{}, err
	}
	var v Value
	var amount string
	err := tx.QueryRow(ctx, `select count, amount::text from counters
		where subject_type = $1 and subject_id = $2 and name = $3 and period = $4`,
		k.Subject.Type, k.Subject.ID, k.Name, k.Period.String()).Scan(&v.Count, &amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return Value{}, nil
	}
	if err != nil {
		return Value{}, err
	}
	return v, v.parse(amount)
}

// Add adds count and amount to a counter in the caller's transaction, so
// the change commits or rolls back with the event that feeds it. Either may
// be negative, to take back an event of a past period.
//
// Add locks the counter's row until the transaction ends. Add to several
// counters in the order Lock uses: a month before its days.
func Add(ctx context.Context, tx pgx.Tx, k Key, count int64, amount decimal.Decimal) error {
	if err := k.check(); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into counters (subject_type, subject_id, name, period, count, amount)
		values ($1, $2, $3, $4, $5, $6::numeric)
		on conflict (subject_type, subject_id, name, period)
		do update set count = counters.count + excluded.count, amount = counters.amount + excluded.amount`,
		k.Subject.Type, k.Subject.ID, k.Name, k.Period.String(), count, amount.String())
	return err
}

// Lock takes the row lock of each counter until the caller's transaction
// ends, creating a zero counter where none exists, and returns their values
// in the order of keys. Another transaction's Lock or Add of the same
// counter waits. Counters are locked in one fixed order whatever the order
// of keys, so two callers locking the same counters don't deadlock.
//
// The order is by subject type, subject id, name and then the period's
// text, each compared byte by byte, so a month comes before its days
// ("2026-12" before "2026-12-14"). Add also locks the counter it changes, so
// a transaction that adds to several counters without calling Lock first
// must add in this order too, or it can deadlock against a Lock of the same
// counters: add to the month, then to the day.
func Lock(ctx context.Context, tx pgx.Tx, keys ...Key) ([]Value, error) {
	for _, k := range keys {
		if err := k.check(); err != nil {
			return nil, err
		}
	}
	order := make([]int, len(keys))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return keys[a].compare(keys[b]) })
	values := make([]Value, len(keys))
	for n, i := range order {
		if n > 0 && keys[i].compare(keys[order[n-1]]) == 0 {
			values[i] = values[order[n-1]]
			continue
		}
		k := keys[i]
		var amount string
		// On conflict, the no-op update takes the existing row's lock.
		err := tx.QueryRow(ctx, `insert into counters (subject_type, subject_id, name, period)
			values ($1, $2, $3, $4)
			on conflict (subject_type, subject_id, name, period)
			do update set count = counters.count
			returning count, amount::text`,
			k.Subject.Type, k.Subject.ID, k.Name, k.Period.String()).Scan(&values[i].Count, &amount)
		if err != nil {
			return nil, err
		}
		if err := values[i].parse(amount); err != nil {
			return nil, err
		}
	}
	return values, nil
}

func (v *Value) parse(amount string) error {
	d, err := decimal.NewFromString(amount)
	if err != nil {
		return fmt.Errorf("counter: reading amount %q: %w", amount, err)
	}
	v.Amount = d
	return nil
}

func (k Key) compare(o Key) int {
	if c := strings.Compare(k.Subject.Type, o.Subject.Type); c != 0 {
		return c
	}
	if c := strings.Compare(k.Subject.ID, o.Subject.ID); c != 0 {
		return c
	}
	if c := strings.Compare(k.Name, o.Name); c != 0 {
		return c
	}
	return strings.Compare(k.Period.String(), o.Period.String())
}
