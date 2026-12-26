package migrate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Seed is data an environment adds once: demo rows, a first organiser, the
// accounts a ledger opens. Run may use the app's sqlc queries (a pgx.Tx is
// their DBTX) or call the app's own functions over tx, so the data passes
// the app's rules (A8).
type Seed struct {
	Name string // permanent: renaming a seed runs it again
	Run  func(ctx context.Context, tx pgx.Tx) error
	// Ended, when set, is called once the transaction that Run was given
	// has ended: committed is true after its commit, and false after a
	// rollback, when Run or the commit failed. It is called before the next
	// seed begins, and not at all when Run wasn't called. A commit runs even
	// when ctx is cancelled after Run returns; if it fails and the database
	// can't then say whether the seed is recorded, Ended isn't called and
	// Seed's error says the outcome is unknown. An app whose own
	// transaction type runs hooks after a commit runs them here (A8).
	Ended func(ctx context.Context, committed bool)
}

// Seed applies each seed not yet recorded, in order, each in its own
// transaction, and records its name in that transaction. It holds the
// Migrator's advisory lock for the whole call, so a second runner waits,
// then skips what the first recorded. Like Up and To, it takes a second
// connection from the pool, besides the one New holds.
func (m *Migrator) Seed(ctx context.Context, seeds ...Seed) error {
	seen := make(map[string]bool, len(seeds))
	for _, s := range seeds {
		switch {
		case s.Name == "":
			return errors.New("migrate: a seed has no name")
		case seen[s.Name]:
			return fmt.Errorf("migrate: seed %q is given twice", s.Name)
		case s.Run == nil:
			return fmt.Errorf("migrate: seed %q has no Run", s.Name)
		}
		seen[s.Name] = true
	}
	return m.locked(ctx, func(conn *pgxpool.Conn) error {
		st, err := m.status(ctx, conn)
		if err != nil {
			return err
		}
		if !st.Current() {
			return fmt.Errorf("%w: the database is at version %d (dirty: %v, skipped: %d), and the files end at %d", ErrNotCurrent, st.Version, st.Dirty, st.Skipped, st.Latest)
		}
		if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_seeds (
			name text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
			return err
		}
		for _, s := range seeds {
			if err := seedOnce(ctx, conn.Conn(), m.recorded, s); err != nil {
				return err
			}
		}
		return nil
	})
}

// seedOnce records s and runs it in one transaction, or skips it when its
// name is already recorded. Once Run has returned, s.Ended learns how the
// transaction ended, after its commit or its rollback.
//
// The commit can't be cancelled: once Run has returned, a cancelled ctx
// would abort it midway, after the server may have committed. When the
// commit still fails, as when the connection drops, recorded asks the
// database whether the seed's name is there, so Ended hears the truth; if
// that can't be told either, Ended isn't called and the error says so.
func seedOnce(ctx context.Context, conn *pgx.Conn, recorded func(context.Context, string) (bool, error), s Seed) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	ran, committed := false, false
	if s.Ended != nil {
		// Deferred before the rollback, so it runs after it. ran stays false
		// when the seed is skipped and when Run panics.
		defer func() {
			if ran {
				s.Ended(ctx, committed)
			}
		}()
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	tag, err := tx.Exec(ctx, "INSERT INTO schema_seeds (name) VALUES ($1) ON CONFLICT (name) DO NOTHING", s.Name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	err = s.Run(ctx, tx)
	ran = true
	if err != nil {
		return fmt.Errorf("migrate: seed %q: %w", s.Name, err)
	}
	if err := tx.Commit(context.WithoutCancel(ctx)); err != nil {
		known, cerr := recorded(context.WithoutCancel(ctx), s.Name)
		switch {
		case cerr != nil:
			ran = false // the outcome is unknown: Ended isn't told either way
			return fmt.Errorf("migrate: seed %q: commit: %w; whether it committed is unknown: %w", s.Name, err, cerr)
		case known:
			committed = true
			return nil // the server committed before the error
		}
		return fmt.Errorf("migrate: seed %q: commit: %w", s.Name, err)
	}
	committed = true
	return nil
}

// recorded reports whether a seed's name is in schema_seeds, on a
// connection of its own, waiting no more than ten seconds.
func (m *Migrator) recorded(ctx context.Context, name string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var ok bool
	err := m.pool.QueryRow(ctx, "SELECT EXISTS (SELECT FROM schema_seeds WHERE name = $1)", name).Scan(&ok)
	return ok, err
}

// forgetSeeds empties the seeds' record, if there is one.
func (m *Migrator) forgetSeeds(ctx context.Context) error {
	var exists bool
	if err := m.pool.QueryRow(ctx, "SELECT to_regclass('schema_seeds') IS NOT NULL").Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return nil
	}
	_, err := m.pool.Exec(ctx, "DELETE FROM schema_seeds")
	return err
}
