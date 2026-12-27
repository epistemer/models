package partition

import (
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// What the settings start at. partitionschema declares them for a cfgx app.
const (
	DefaultSize           = Month
	DefaultAhead          = 3
	DefaultCloseAfterDays = 90
	DefaultQuietHours     = "02:00-05:00"
	DefaultLockWait       = time.Second
)

// Settings are one table's. Each is read whenever it is used, so an admin's
// change holds from the next Work.
type Settings interface {
	Size() Size          // of the partitions made from now on; those there keep theirs
	Ahead() int          // how many are ready before their time, at least 2
	CloseAfterDays() int // after a partition's last day; 0 closes none
	CloseTo() string     // the tablespace that closed ones move to, "" for none; the whole table can wait while one moves
}

// Config are the settings that all tables share.
type Config interface {
	PartitionsQuietHours() string        // "02:00-05:00": when partitions are closed and moved
	PartitionsQuietZone() *time.Location // the time zone of the quiet hours
	PartitionsLockWait() time.Duration   // how long a step that finds a table busy pauses before it tries again
}

type defaults struct{}

func (defaults) Size() Size                          { return DefaultSize }
func (defaults) Ahead() int                          { return DefaultAhead }
func (defaults) CloseAfterDays() int                 { return DefaultCloseAfterDays }
func (defaults) CloseTo() string                     { return "" }
func (defaults) PartitionsQuietHours() string        { return DefaultQuietHours }
func (defaults) PartitionsQuietZone() *time.Location { return time.UTC }
func (defaults) PartitionsLockWait() time.Duration   { return DefaultLockWait }

// Option is what New takes after its settings: a table's Set, a clock or a logger.
type Option interface{ apply(*options) }

type options struct {
	sets  []Set
	clock Clock
	log   *slog.Logger
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) { f(o) }

// Clock tells the time.
type Clock interface{ Now() time.Time }

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

// WithClock sets the clock that says which partition is today's. Without it
// that is the computer's.
func WithClock(c Clock) Option { return optionFunc(func(o *options) { o.clock = c }) }

// WithLogger sets where Partitions logs what it made, closed and moved, and
// what it left for the next run. Without it that is slog.Default().
func WithLogger(l *slog.Logger) Option { return optionFunc(func(o *options) { o.log = l }) }

// ValidQuietHours reports what is wrong with s as quiet hours: two times of
// a day, "02:00-05:00". They may go over midnight, and two equal times are the
// whole day.
func ValidQuietHours(s string) error {
	_, _, err := quietHours(s)
	return err
}

func quietHours(s string) (from, until time.Duration, err error) {
	a, b, ok := strings.Cut(s, "-")
	f, err1 := time.Parse("15:04", a)
	u, err2 := time.Parse("15:04", b)
	if !ok || err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("partition: %q is not quiet hours, such as %s", s, DefaultQuietHours)
	}
	return sinceMidnight(f), sinceMidnight(u), nil
}

func sinceMidnight(t time.Time) time.Duration {
	return time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute
}

// quiet reports whether now is in c's quiet hours.
func quiet(c Config, now time.Time) (bool, error) {
	from, until, err := quietHours(c.PartitionsQuietHours())
	if err != nil {
		return false, err
	}
	if z := c.PartitionsQuietZone(); z != nil {
		now = now.In(z)
	} else {
		now = now.UTC()
	}
	at := sinceMidnight(now)
	if from < until {
		return from <= at && at < until, nil
	}
	return at >= from || at < until, nil
}
