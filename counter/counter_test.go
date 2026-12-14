package counter

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

// url is the server the database tests use; they skip without it. CI sets
// it on Linux.
var url = os.Getenv("MODELS_TEST_DATABASE_URL")

// db returns a pool on a new database holding Schema, dropped at cleanup.
func db(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if url == "" {
		t.Skip("MODELS_TEST_DATABASE_URL isn't set")
	}
	ctx := t.Context()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(context.Background())
	b := make([]byte, 6)
	rand.Read(b)
	name := "counter_test_" + hex.EncodeToString(b)
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(context.Background(), url)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close(context.Background())
		c.Exec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)")
	})
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, Schema); err != nil {
		t.Fatal(err)
	}
	return pool
}

func key(t *testing.T, name, period string) Key {
	t.Helper()
	p, err := ParsePeriod(period)
	if err != nil {
		t.Fatal(err)
	}
	return Key{Subject{"merchant", "42"}, name, p}
}

func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// in runs f in a transaction and commits it unless f fails.
func in(t *testing.T, pool *pgxpool.Pool, f func(pgx.Tx) error) error {
	t.Helper()
	return pgx.BeginFunc(t.Context(), pool, f)
}

func get(t *testing.T, pool *pgxpool.Pool, k Key) (v Value) {
	t.Helper()
	if err := in(t, pool, func(tx pgx.Tx) (err error) {
		v, err = Get(t.Context(), tx, k)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAddAndGet(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	k := key(t, "payments", "2026-12-11")
	if v := get(t, pool, k); v.Count != 0 || !v.Amount.IsZero() {
		t.Fatalf("a counter never fed: %+v", v)
	}
	// 0.1 + 0.2 is exactly 0.3: no floating point anywhere.
	for _, a := range []string{"0.1", "0.2", "1000000000000000000000.01"} {
		if err := in(t, pool, func(tx pgx.Tx) error { return Add(ctx, tx, k, 1, dec(a)) }); err != nil {
			t.Fatal(err)
		}
	}
	v := get(t, pool, k)
	if v.Count != 3 || !v.Amount.Equal(dec("1000000000000000000000.31")) {
		t.Fatalf("after three adds: %d %s", v.Count, v.Amount)
	}
	// Taking an event back.
	if err := in(t, pool, func(tx pgx.Tx) error { return Add(ctx, tx, k, -1, dec("-0.2")) }); err != nil {
		t.Fatal(err)
	}
	if v := get(t, pool, k); v.Count != 2 || !v.Amount.Equal(dec("1000000000000000000000.11")) {
		t.Fatalf("after taking one back: %d %s", v.Count, v.Amount)
	}
	// Each period, name and subject is its own counter.
	for _, other := range []Key{
		key(t, "payments", "2026-12-12"),
		key(t, "payments", "2026-12"),
		key(t, "transfers", "2026-12-11"),
		{Subject{"merchant", "43"}, "payments", k.Period},
		{Subject{"address", "42"}, "payments", k.Period},
	} {
		if v := get(t, pool, other); v.Count != 0 {
			t.Errorf("%+v: %+v", other, v)
		}
	}
}

func TestRollbackCountsNothing(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	k := key(t, "payments", "2026-12")
	boom := errors.New("the event failed")
	err := in(t, pool, func(tx pgx.Tx) error {
		if err := Add(ctx, tx, k, 1, dec("50")); err != nil {
			return err
		}
		if v, err := Get(ctx, tx, k); err != nil || v.Count != 1 {
			t.Errorf("inside the transaction: %+v %v", v, err)
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if v := get(t, pool, k); v.Count != 0 || !v.Amount.IsZero() {
		t.Fatalf("a rolled-back event counted: %+v", v)
	}
}

func TestIncompleteKey(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	p, _ := ParsePeriod("2026-12")
	for _, k := range []Key{
		{Subject{"", "1"}, "n", p},
		{Subject{"merchant", "1"}, "", p},
		{Subject{"merchant", "1"}, "n", Period{}},
	} {
		err := in(t, pool, func(tx pgx.Tx) error {
			if _, err := Get(ctx, tx, k); !errors.Is(err, ErrKey) {
				t.Errorf("Get(%+v): %v", k, err)
			}
			if err := Add(ctx, tx, k, 1, dec("1")); !errors.Is(err, ErrKey) {
				t.Errorf("Add(%+v): %v", k, err)
			}
			if _, err := Lock(ctx, tx, key(t, "ok", "2026-12"), k); !errors.Is(err, ErrKey) {
				t.Errorf("Lock(%+v): %v", k, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	// An empty subject id is a subject: the app's own settings, say.
	k := Key{Subject{"settings", ""}, "n", p}
	if err := in(t, pool, func(tx pgx.Tx) error { return Add(ctx, tx, k, 1, dec("1")) }); err != nil {
		t.Fatal(err)
	}
	// The table refuses a period that isn't one, written by other code.
	_, err := pool.Exec(ctx, `insert into counters (subject_type, subject_id, name, period) values ('a', '1', 'n', 'today')`)
	if err == nil {
		t.Error("the table took the period 'today'")
	}
}

func TestLockReturnsValuesInOrder(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	a, b := key(t, "z", "2026-12-11"), key(t, "a", "2026-12")
	if err := in(t, pool, func(tx pgx.Tx) error { return Add(ctx, tx, a, 2, dec("7.5")) }); err != nil {
		t.Fatal(err)
	}
	err := in(t, pool, func(tx pgx.Tx) error {
		v, err := Lock(ctx, tx, a, b, a)
		if err != nil {
			return err
		}
		if len(v) != 3 || v[0].Count != 2 || !v[0].Amount.Equal(dec("7.5")) || v[1].Count != 0 || v[2] != v[0] {
			t.Errorf("Lock: %+v", v)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if v := get(t, pool, a); v.Count != 2 {
		t.Errorf("Lock changed the counter: %+v", v)
	}
}

// TestLockHoldsALimit is the reason for Lock: many events at once against a
// limit of 3 per day, on a counter that has no row yet. Without the lock,
// several read 0 and all pass.
func TestLockHoldsALimit(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	k := key(t, "transfers", "2026-12-11")
	const limit, events = 3, 12
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		passed int
	)
	start := make(chan struct{})
	for range events {
		wg.Go(func() {
			<-start
			err := in(t, pool, func(tx pgx.Tx) error {
				v, err := Lock(ctx, tx, k)
				if err != nil {
					return err
				}
				if v[0].Count+1 > limit {
					return nil
				}
				time.Sleep(5 * time.Millisecond) // widen the window a race needs
				if err := Add(ctx, tx, k, 1, dec("10")); err != nil {
					return err
				}
				mu.Lock()
				passed++
				mu.Unlock()
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if v := get(t, pool, k); passed != limit || v.Count != limit || !v.Amount.Equal(dec("30")) {
		t.Fatalf("passed %d, counter %+v; want %d", passed, v, limit)
	}
}

// TestLockOrderAvoidsDeadlock locks two counters in opposite orders from
// two transactions at once, many times.
func TestLockOrderAvoidsDeadlock(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	a, b := key(t, "a", "2026-12"), key(t, "b", "2026-12")
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			keys := []Key{a, b}
			if i%2 == 1 {
				keys = []Key{b, a}
			}
			if err := in(t, pool, func(tx pgx.Tx) error {
				if _, err := Lock(ctx, tx, keys...); err != nil {
					return err
				}
				time.Sleep(time.Millisecond)
				return Add(ctx, tx, keys[0], 1, dec("1"))
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if va, vb := get(t, pool, a), get(t, pool, b); va.Count+vb.Count != 20 {
		t.Fatalf("a %+v, b %+v", va, vb)
	}
}

// TestAddInLockOrder: Lock's order is documented, and a transaction that
// adds to several counters in that order (a month before its days) doesn't
// deadlock against Lock (review of 2026-12-14).
func TestAddInLockOrder(t *testing.T) {
	pool := db(t)
	ctx := t.Context()
	month, day := key(t, "a", "2026-12"), key(t, "a", "2026-12-14")
	if month.compare(day) >= 0 {
		t.Fatal("a month doesn't come before its days")
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := in(t, pool, func(tx pgx.Tx) error {
				if i%2 == 0 {
					_, err := Lock(ctx, tx, day, month)
					return err
				}
				if err := Add(ctx, tx, month, 1, dec("1")); err != nil {
					return err
				}
				time.Sleep(time.Millisecond)
				return Add(ctx, tx, day, 1, dec("1"))
			}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}
