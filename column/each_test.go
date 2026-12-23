package column_test

import (
	"reflect"
	"testing"

	"github.com/epistemer/i18n"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/option"
)

// size is an enum's type, as models generates it.
type size string

func (s size) Value() string    { return string(s) }
func (s size) Label() i18n.TKer { return i18n.Key("enum.size."+string(s), string(s)) }

type (
	tag  string
	tags []tag
)

func each(elem column.Kind, v any) column.Value {
	return column.Each(elem, func(any) any { return v })(nil)
}

func TestEach(t *testing.T) {
	a, seven, small, red := "a", int32(7), size("small"), &shade{code: "red"}
	text := func(ss ...string) column.Value {
		v := column.Value{Many: []column.Value{}}
		for _, s := range ss {
			v.Many = append(v.Many, column.Value{Text: s})
		}
		return v
	}
	ints := func(ns ...int64) column.Value {
		v := column.Value{Many: []column.Value{}}
		for _, n := range ns {
			v.Many = append(v.Many, column.Value{Int: n})
		}
		return v
	}
	sizes := func(ss ...option.SelectOption) column.Value {
		v := column.Value{Many: []column.Value{}}
		for _, s := range ss {
			v.Many = append(v.Many, column.Value{Enum: s})
		}
		return v
	}
	null := column.Value{Null: true}
	for _, tc := range []struct {
		name string
		elem column.Kind
		v    any
		want column.Value
	}{
		{"text", column.Text, []string{"a", "", "b"}, text("a", "", "b")},
		{"no text", column.Text, []string{}, text()},
		{"null text", column.Text, []string(nil), null},
		{"a null among text", column.Text, []*string{&a, nil}, text("a")},
		{"only nulls", column.Text, []*string{nil}, text()},
		{"valuers, one null", column.Text, []fakeText{{String: "a", Valid: true}, {}}, text("a")},
		{"named types", column.Text, tags{"a"}, text("a")},
		{"integers", column.Integer, []int64{1, -2}, ints(1, -2)},
		{"small integers", column.Integer, []int16{3}, ints(3)},
		{"a null among integers", column.Integer, []*int32{nil, &seven}, ints(7)},
		{"null integers", column.Integer, []int32(nil), null},
		{"options", column.Enum, []size{"small", "large"}, sizes(size("small"), size("large"))},
		{"null options", column.Enum, []size(nil), null},
		{"no options", column.Enum, []size{}, sizes()},
		{"a null among options", column.Enum, []*size{&small, nil}, sizes(size("small"))},
		{"any options, one nil", column.Enum, []option.SelectOption{small, nil}, sizes(size("small"))},
		{"any options, one a nil pointer", column.Enum, []option.SelectOption{&small, (*size)(nil), red}, sizes(size("small"), red)},
	} {
		if got := each(tc.elem, tc.v); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// Each panics where the column is declared, not on a row.
func TestEachPanics(t *testing.T) {
	for _, tc := range []struct {
		name string
		elem column.Kind
		v    any
		want string
	}{
		{"numbers", column.Number, []float64{1}, "column: Each can't read values of kind number: they are text, integer or enum"},
		{"many of many", column.Many, [][]string{}, "column: Each can't read values of kind many: they are text, integer or enum"},
		{"one value", column.Text, "a", "column: many can't read string"},
		{"no type", column.Text, nil, "column: many can't read a field of interface type"},
		{"text as integers", column.Integer, []string{"1"}, "column: integer can't read []string"},
		{"nested", column.Text, [][]string{}, "column: text can't read [][]string"},
		{"any values", column.Text, []any{"a"}, "column: text can't read []interface {}"},
		{"strings as options", column.Enum, []string{"small"}, "column: enum can't read []string"},
	} {
		if got := catchPanic(func() { column.Each(tc.elem, func(any) any { return tc.v }) }); got != tc.want {
			t.Errorf("%s: panic %q, want %q", tc.name, got, tc.want)
		}
	}
}
