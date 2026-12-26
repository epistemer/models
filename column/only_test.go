package column_test

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/epistemer/i18n"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/listing"
	"github.com/epistemer/models/option"
)

// fit is an option as a generated enum is, a string type.
type fit string

func (s fit) Value() string    { return string(s) }
func (s fit) Label() i18n.TKer { return i18n.Key("size."+string(s), string(s)) }

const (
	small fit = "small"
	large fit = "large"
)

func col(name string, k column.Kind) column.Column[toy] {
	return column.Column[toy]{Name: name, Kind: k}
}

func manyOf(name string, elem column.Kind) column.Column[toy] {
	return column.Column[toy]{Name: name, Kind: column.Many, Elem: elem}
}

func withFits(c column.Column[toy]) column.Column[toy] {
	c.Options = []option.SelectOption{small, large}
	return c
}

func TestOnly(t *testing.T) {
	day := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	id := [16]byte{0x12, 0x3e, 0x45, 0x67, 0xe8, 0x9b, 0x12, 0xd3, 0xa4, 0x56, 0x42, 0x66, 0x14, 0x17, 0x40, 0x00}
	red, s := &shade{code: "red"}, withFits(col("size", column.Enum))
	for name, tc := range map[string]struct {
		o     column.Only[toy]
		op    listing.Op
		value any // of the filter
		plain column.Value
	}{
		"text":                      {col("name", column.Text).Is("Bear"), listing.Eq, "Bear", column.Value{Text: "Bear"}},
		"no text":                   {col("name", column.Text).Is(""), listing.Eq, "", column.Value{}},
		"a named string":            {col("name", column.Text).Not(grade("a")), listing.Ne, grade("a"), column.Value{Text: "a"}},
		"a UUID":                    {col("ref", column.Text).Is(id), listing.Eq, id, column.Value{Text: "123e4567-e89b-12d3-a456-426614174000"}},
		"an integer":                {col("count", column.Integer).From(3), listing.Ge, 3, column.Value{Int: 3}},
		"zero":                      {col("count", column.Integer).To(int32(0)), listing.Le, int32(0), column.Value{}},
		"a number":                  {col("ratio", column.Number).Before(.5), listing.Lt, .5, column.Value{Num: .5}},
		"exact digits":              {col("price", column.Number).Is(cents(1234)), listing.Eq, cents(1234), column.Value{Num: 12.34, Text: "12.34"}},
		"a bool":                    {col("sold", column.Bool).Is(false), listing.Eq, false, column.Value{}},
		"a date":                    {col("day", column.Date).From(day), listing.Ge, day, column.Value{Time: day}},
		"a time":                    {col("at", column.Time).Before(day), listing.Lt, day, column.Value{Time: day}},
		"an option":                 {s.Is(small), listing.Eq, small, column.Value{Enum: small}},
		"an option's text":          {s.Not("large"), listing.Ne, "large", column.Value{Enum: large}},
		"an option in text":         {col("size", column.Text).Is(small), listing.Eq, small, column.Value{Text: "small"}},
		"an option that isn't text": {col("shade", column.Enum).Is(red), listing.Eq, "red", column.Value{Enum: red}},
		"one of many":               {manyOf("counts", column.Integer).Has(int64(3)), listing.Has, int64(3), column.Value{Int: 3}},
		"one of many options":       {withFits(manyOf("sizes", column.Enum)).Has(large), listing.Has, large, column.Value{Enum: large}},
	} {
		f := tc.o.Filter()
		if f.Column == "" || f.Op != tc.op || !reflect.DeepEqual(f.Value, tc.value) {
			t.Errorf("%s: the filter is %+v, want %s %v", name, f, tc.op, tc.value)
		}
		if !reflect.DeepEqual(tc.o.Value(), tc.plain) {
			t.Errorf("%s: the value is %+v, want %+v", name, tc.o.Value(), tc.plain)
		}
	}

	// A null enum as sqlc writes one, which holds a value.
	if o := s.Is(sql.NullString{String: "large", Valid: true}); o.Value().Enum != option.SelectOption(large) {
		t.Errorf("an enum that may be null: %+v", o)
	}

	// A pointer is what it points to.
	seven := int64(7)
	if o := col("left", column.Integer).Is(&seven); o.Value().Int != 7 || o.Filter().Value != any(&seven) {
		t.Errorf("a pointer: %+v", o)
	}
	big := large
	if o := s.Is(&big); o.Value().Enum != option.SelectOption(large) {
		t.Errorf("a pointer to an option: %+v", o)
	}
}

func TestOnlyRefuses(t *testing.T) {
	var none *int64
	var shadeless *shade
	s := withFits(col("size", column.Enum))
	for want, ask := range map[string]func() column.Only[toy]{
		`Is on "count": column: integer can't read string`:         func() column.Only[toy] { return col("count", column.Integer).Is("3") },
		`Is on "sold": column: bool can't read string`:             func() column.Only[toy] { return col("sold", column.Bool).Is("true") },
		`From on "at": column: time can't read int`:                func() column.Only[toy] { return col("at", column.Time).From(3) },
		`Is on "name": column: text can't read []string`:           func() column.Only[toy] { return col("name", column.Text).Is([]string{"a"}) },
		`Is on "name": a null, which nothing equals`:               func() column.Only[toy] { return col("name", column.Text).Is(nil) },
		`Not on "left": a null, which nothing equals`:              func() column.Only[toy] { return col("left", column.Integer).Not(none) },
		`Is on "shade": a null, which nothing equals`:              func() column.Only[toy] { return col("shade", column.Enum).Is(shadeless) },
		`Is on "size": "huge", which isn't one of its options`:     func() column.Only[toy] { return s.Is("huge") },
		`Not on "size": "", which isn't one of its options`:        func() column.Only[toy] { return s.Not(fit("")) },
		`Not on "size": a null, which nothing equals`:              func() column.Only[toy] { return s.Not(sql.NullString{}) },
		`Is on "size": column: text can't read int`:                func() column.Only[toy] { return s.Is(1) },
		`Is on "counts", which holds many values: ask what it Has`: func() column.Only[toy] { return manyOf("counts", column.Integer).Is(1) },
		`Has on "count", which holds one value`:                    func() column.Only[toy] { return col("count", column.Integer).Has(1) },
		`Has on "counts": column: integer can't read string`:       func() column.Only[toy] { return manyOf("counts", column.Integer).Has("1") },
		`Has on "sizes": "huge", which isn't one of its options`:   func() column.Only[toy] { return withFits(manyOf("sizes", column.Enum)).Has("huge") },
		`Is on a column with no name`:                              func() column.Only[toy] { return column.Column[toy]{Kind: column.Text}.Is("a") },
		`Is on "ref": column: column_test.ref.Value(): no value`:   func() column.Only[toy] { return col("ref", column.Text).Is(ref("b-1")) },
	} {
		func() {
			defer func() {
				if got, _ := recover().(string); got != "column: "+want {
					t.Errorf("it says %q, want %q", got, "column: "+want)
				}
			}()
			ask()
		}()
	}
}

func TestWhere(t *testing.T) {
	var asked listing.Query
	gone := errors.New("gone")
	list := func(_ context.Context, src listing.Source) ([]toy, int64, error) {
		if src == nil {
			panic("models: ListToyView: src is nil")
		}
		asked = src.ListingQuery()
		return []toy{{name: "Bear"}}, 1, gone
	}
	sold, some := col("sold", column.Bool).Is(true), col("count", column.Integer).From(1)
	narrow := column.Where(list, sold, some)

	own := make([]listing.Filter, 1, 8) // with room, which Where must leave alone
	own[0] = listing.Filter{Column: "name", Op: listing.Eq, Value: "Bear"}
	src := listing.Query{Search: "b", SearchIn: []string{"name"}, Filters: own, Sort: []listing.Sort{{Column: "name"}}, Limit: 2, Offset: 4, NoTotal: true}
	rows, n, err := narrow(t.Context(), src)
	if len(rows) != 1 || n != 1 || !errors.Is(err, gone) {
		t.Errorf("the listing's answer didn't come back: %v, %d, %v", rows, n, err)
	}
	want := src
	want.Filters = []listing.Filter{own[0], sold.Filter(), some.Filter()}
	if !reflect.DeepEqual(asked, want) {
		t.Errorf("asked %+v, want %+v", asked, want)
	}
	if spare := own[:2][1]; spare != (listing.Filter{}) {
		t.Errorf("the caller's filters were written over: %+v", spare)
	}
	if _, _, _ = narrow(t.Context(), listing.Query{}); len(asked.Filters) != 2 {
		t.Errorf("asked again with %+v", asked.Filters)
	}
	for name, f := range map[string]func(){
		"ListToyView: src is nil": func() { _, _, _ = narrow(t.Context(), nil) },
		"Where needs a listing":   func() { column.Where[toy](nil) },
	} {
		func() {
			defer func() {
				if got, _ := recover().(string); !strings.Contains(got, name) {
					t.Errorf("it says %q, want %q", got, name)
				}
			}()
			f()
		}()
	}
}
