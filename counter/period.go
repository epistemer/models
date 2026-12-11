package counter

import (
	"errors"
	"fmt"
	"time"
)

// Span is a kind of period that a rule names: a limit "per day" or "per
// month".
type Span string

const (
	Day   Span = "day"   // a calendar day in the app's zone
	Month Span = "month" // a calendar month in the app's zone
)

// ErrSpan is returned for a span other than Day and Month.
var ErrSpan = errors.New("counter: unknown span")

// ErrPeriod is returned for text that isn't a period.
var ErrPeriod = errors.New("counter: not a period")

// Period is one day or one calendar month. It names a date, not an
// instant: which instants fall in it depends on the zone of the Calendar
// that made it. The zero Period is no period.
type Period struct {
	span  Span
	year  int
	month time.Month
	day   int // 0 for a month
}

// Span is the period's kind.
func (p Period) Span() Span { return p.span }

// IsZero reports the zero Period.
func (p Period) IsZero() bool { return p.span == "" }

// String is "2026-12-11" for a day and "2026-12" for a month, the form the
// table stores and ParsePeriod reads.
func (p Period) String() string {
	switch p.span {
	case Day:
		return fmt.Sprintf("%04d-%02d-%02d", p.year, p.month, p.day)
	case Month:
		return fmt.Sprintf("%04d-%02d", p.year, p.month)
	}
	return ""
}

// Next is the period after p, of the same span.
func (p Period) Next() Period {
	switch p.span {
	case Day:
		return dayOf(time.Date(p.year, p.month, p.day+1, 0, 0, 0, 0, time.UTC))
	case Month:
		return monthOf(time.Date(p.year, p.month+1, 1, 0, 0, 0, 0, time.UTC))
	}
	return p
}

// ParsePeriod reads the text String gives.
func ParsePeriod(s string) (Period, error) {
	if t, err := time.Parse("2006-01-02", s); err == nil && len(s) == 10 {
		return dayOf(t), nil
	}
	if t, err := time.Parse("2006-01", s); err == nil && len(s) == 7 {
		return monthOf(t), nil
	}
	return Period{}, fmt.Errorf("%w: %q", ErrPeriod, s)
}

func dayOf(t time.Time) Period {
	y, m, d := t.Date()
	return Period{Day, y, m, d}
}

func monthOf(t time.Time) Period {
	y, m, _ := t.Date()
	return Period{Month, y, m, 0}
}

// Calendar turns instants into periods in one zone, the app's own.
type Calendar struct{ loc *time.Location }

// In is the calendar of loc. It panics on a nil loc: a calendar with no
// zone would quietly count in UTC.
func In(loc *time.Location) Calendar {
	if loc == nil {
		panic("counter: In(nil)")
	}
	return Calendar{loc}
}

// Period is the period of span that holds t in the calendar's zone.
func (c Calendar) Period(span Span, t time.Time) (Period, error) {
	if c.loc == nil {
		panic("counter: zero Calendar; use In")
	}
	t = t.In(c.loc)
	switch span {
	case Day:
		return dayOf(t), nil
	case Month:
		return monthOf(t), nil
	}
	return Period{}, fmt.Errorf("%w: %q", ErrSpan, span)
}
