package migrate

import (
	"context"
	"errors"
	"fmt"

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
	// seed begins, and not at all when Run wasn't called. An app whose own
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
		st, err := m.Status(ctx)
		if err != nil {
			return err
		}
		if !st.Current() {
			return fmt.Errorf("%w: the database is at version %d (dirty: %v), and the files end at %d", ErrNotCurrent, st.Version, st.Dirty, st.Latest)
		}
		if _, err := conn.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_seeds (
			name text PRIMARY KEY,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
			return err
		}
		for _, s := range seeds {
			if err := seedOnce(ctx, conn.Conn(), s); err != nil {
				return err
			}
		}
		return nil
	})
}

// seedOnce records s and runs it in one transaction, or skips it when its
// name is already recorded. Once Run has returned, s.Ended learns how the
// transaction ended, after its commit or its rollback.
func seedOnce(ctx context.Context, conn *pgx.Conn, s Seed) error {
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
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migrate: seed %q: commit: %w", s.Name, err)
	}
	committed = true
	return nil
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
