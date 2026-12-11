package counter

import (
	"errors"
	"testing"
	"time"
)

func TestPeriodText(t *testing.T) {
	for _, s := range []string{"2026-12-11", "2026-12", "0999-01-01", "2028-02-29"} {
		p, err := ParsePeriod(s)
		if err != nil {
			t.Fatalf("ParsePeriod(%q): %v", s, err)
		}
		if p.String() != s {
			t.Errorf("ParsePeriod(%q).String() = %q", s, p.String())
		}
	}
	for _, s := range []string{"", "2026", "2026-13", "2026-02-30", "2026-1-01", "26-12-11", "2026-12-11 ", "2027-02-29"} {
		if _, err := ParsePeriod(s); !errors.Is(err, ErrPeriod) {
			t.Errorf("ParsePeriod(%q) = %v, want ErrPeriod", s, err)
		}
	}
	if (Period{}).String() != "" || !(Period{}).IsZero() {
		t.Error("the zero Period isn't empty")
	}
}

func TestNext(t *testing.T) {
	for from, want := range map[string]string{
		"2026-12-31": "2027-01-01",
		"2028-02-28": "2028-02-29",
		"2026-02-28": "2026-03-01",
		"2026-12":    "2027-01",
		"2026-01":    "2026-02",
	} {
		p, _ := ParsePeriod(from)
		if got := p.Next(); got.String() != want || got.Span() != p.Span() {
			t.Errorf("%s.Next() = %s (%s), want %s", from, got, got.Span(), want)
		}
	}
}

func TestCalendar(t *testing.T) {
	cairo, err := time.LoadLocation("Africa/Cairo")
	if err != nil {
		t.Skip(err)
	}
	c := In(cairo)
	// 22:30 UTC on 31 December is already 1 January in Cairo (UTC+2).
	at := time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC)
	for span, want := range map[Span]string{Day: "2027-01-01", Month: "2027-01"} {
		p, err := c.Period(span, at)
		if err != nil || p.String() != want || p.Span() != span {
			t.Errorf("Period(%s) = %v, %v; want %s", span, p, err, want)
		}
	}
	if p, _ := In(time.UTC).Period(Day, at); p.String() != "2026-12-31" {
		t.Errorf("in UTC: %s", p)
	}
	if _, err := c.Period("week", at); !errors.Is(err, ErrSpan) {
		t.Errorf("week: %v, want ErrSpan", err)
	}
	defer func() {
		if recover() == nil {
			t.Error("In(nil) didn't panic")
		}
	}()
	In(nil)
}
