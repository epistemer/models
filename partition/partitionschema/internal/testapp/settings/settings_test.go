package settings

import (
	"context"
	"testing"
	"time"

	"github.com/epistemer/cfgx"
	"github.com/epistemer/cfgx/cfgxtest"

	"github.com/epistemer/models/partition"
)

// The generated settings are partition's, and each table's take one line a
// getter.
var _ partition.Config = (*Serve)(nil)

type orders struct{ s PartitionsOrders }

func (o orders) Size() partition.Size { return o.s.PartitionsOrdersSize() }
func (o orders) Ahead() int           { return o.s.PartitionsOrdersAhead() }
func (o orders) CloseAfterDays() int  { return o.s.PartitionsOrdersCloseAfterDays() }
func (o orders) CloseTo() string      { return o.s.PartitionsOrdersCloseTo() }

var _ partition.Settings = orders{}

func TestGenerated(t *testing.T) { cfgxtest.AssertGenerated(t) }

func load(env map[string]string) (*Serve, error) {
	return LoadServe(context.Background(), cfgx.WithEnv(env))
}

func TestDefaults(t *testing.T) {
	s, err := load(map[string]string{"TOY_STORAGE_BOLT": t.TempDir() + "/app.db"})
	if err != nil {
		t.Fatal(err)
	}
	o := orders{s}
	if s.PartitionsQuietHours() != "02:00-05:00" || s.PartitionsQuietZone() != time.UTC || s.PartitionsLockWait() != time.Second ||
		o.Size() != partition.Month || o.Ahead() != 3 || o.CloseAfterDays() != 90 || o.CloseTo() != "" {
		t.Errorf("%s %s %s; %s %d %d %q", s.PartitionsQuietHours(), s.PartitionsQuietZone(), s.PartitionsLockWait(), o.Size(), o.Ahead(), o.CloseAfterDays(), o.CloseTo())
	}
}

// Values that the module couldn't work with are refused when they are set.
func TestRefusals(t *testing.T) {
	for _, c := range []struct{ key, good, bad string }{
		{"QUIET_HOURS", "22:30-04:00", "at night"},
		{"QUIET_ZONE", "Africa/Cairo", "Nowhere/Else"},
		{"LOCK_WAIT", "10ms", "1ms"},
		{"ORDERS_SIZE", "week", "day"},
		{"ORDERS_AHEAD", "2", "1"},
		{"PAGE_VISITS_CLOSE_AFTER_DAYS", "0", "-1"},
	} {
		env := map[string]string{"TOY_STORAGE_BOLT": t.TempDir() + "/app.db"}
		env["TOY_PARTITIONS_"+c.key] = c.good
		if _, err := load(env); err != nil {
			t.Errorf("%s=%s: %v", c.key, c.good, err)
		}
		env["TOY_PARTITIONS_"+c.key] = c.bad
		if _, err := load(env); err == nil {
			t.Errorf("%s=%s was accepted", c.key, c.bad)
		}
	}
}
