package migrate

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Seed is SQL data an environment adds once: demo rows, a first organiser.
// Run may use the app's sqlc queries: a pgx.Tx is their DBTX.
type Seed struct {
	Name string // permanent: renaming a seed runs it again
	Run  func(ctx context.Context, tx pgx.Tx) error
}

// seedsLock is the advisory lock Seed holds, made unique to the database
// and schema by the key's text.
const seedsLock = `hashtextextended(current_database() || '.' || current_schema() || '.schema_seeds', 0)`

// Seed applies each seed not yet recorded, in order, each in its own
// transaction, and records its name in that transaction. It holds an
// advisory lock for the whole call, so a second runner waits, then skips
// what the first recorded. Seed takes a second connection from the pool,
// besides the one New holds.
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
	st, err := m.Status(ctx)
	if err != nil {
		return err
	}
	if !st.Current() {
		return fmt.Errorf("%w: the database is at version %d (dirty: %v), and the files end at %d", ErrNotCurrent, st.Version, st.Dirty, st.Latest)
	}

	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock("+seedsLock+")"); err != nil {
		return err
	}
	defer conn.Exec(context.WithoutCancel(ctx), "SELECT pg_advisory_unlock("+seedsLock+")")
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
}

// seedOnce records s and runs it in one transaction, or skips it when its
// name is already recorded.
func seedOnce(ctx context.Context, conn *pgx.Conn, s Seed) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	tag, err := tx.Exec(ctx, "INSERT INTO schema_seeds (name) VALUES ($1) ON CONFLICT (name) DO NOTHING", s.Name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if err := s.Run(ctx, tx); err != nil {
		return fmt.Errorf("migrate: seed %q: %w", s.Name, err)
	}
	return tx.Commit(ctx)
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
