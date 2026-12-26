package partition

import (
	"fmt"
	"time"
)

// Size is how much time one partition holds.
type Size string

// The sizes. There is no day: ten years of days are 3,650 partitions, and a
// query that names none of them opens them all.
const (
	Week    Size = "week" // from Monday
	Month   Size = "month"
	Quarter Size = "quarter"
)

// floor is the last boundary of s that isn't after day.
func (s Size) floor(day time.Time) (time.Time, error) {
	y, m, d := day.Date()
	switch s {
	case Week:
		return date(y, m, d-(int(day.Weekday())+6)%7), nil
	case Month:
		return date(y, m, 1), nil
	case Quarter:
		return date(y, m-(m-1)%3, 1), nil
	}
	return time.Time{}, fmt.Errorf("partition: %q is not a size", string(s))
}

// next is the first boundary of s after day.
func (s Size) next(day time.Time) (time.Time, error) {
	from, err := s.floor(day)
	switch s {
	case Week:
		return from.AddDate(0, 0, 7), err
	case Month:
		return from.AddDate(0, 1, 0), err
	}
	return from.AddDate(0, 3, 0), err
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// dayOf is the UTC day that holds t, as its midnight.
func dayOf(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return date(y, m, d)
}

// The layout of a dated id: days since epoch above seqBits bits of a sequence.
const (
	seqBits = 37
	maxDay  = 1<<16 - 1 // 53 bits in all, which a JavaScript number holds
)

var epoch = date(2000, 1, 1)

// floorID is the first dated id of day, as dated_id_floor in Schema.
func floorID(day time.Time) (int64, error) {
	n := int64(day.Sub(epoch) / (24 * time.Hour))
	if n < 0 || n > maxDay {
		return 0, fmt.Errorf("partition: a dated id can't hold %s, only days from 2000 to June 2179", day.Format(time.DateOnly))
	}
	return n << seqBits, nil
}

// idDay is the day whose first id is id, or false when id isn't a day's first.
func idDay(id int64) (time.Time, bool) {
	if id < 0 || id&(1<<seqBits-1) != 0 {
		return time.Time{}, false
	}
	return epoch.AddDate(0, 0, int(id>>seqBits)), true
}
