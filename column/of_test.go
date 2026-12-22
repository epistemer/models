package column_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/epistemer/i18n"

	"github.com/epistemer/models/column"
	"github.com/epistemer/models/option"
)

type grade string

type shade struct{ code string }

func (s *shade) Value() string    { return s.code }
func (s *shade) Label() i18n.TKer { return i18n.Key("shade."+s.code, s.code) }

type toy struct {
	name  string
	grade grade
	count int32
	stock uint8
	ratio float64
	sold  bool
	at    time.Time
	left  *int64
	shade *shade
	pick  option.SelectOption
}

func TestOf(t *testing.T) {
	at, seven := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC), int64(7)
	red := &shade{code: "red"}
	full := toy{name: "Bear", grade: "a", count: 3, stock: 4, ratio: .5, sold: true, at: at, left: &seven, shade: red, pick: red}
	key := func(k string) i18n.TKer { return i18n.Key("toys."+k, k) }
	null := column.Value{Null: true}
	for _, tc := range []struct {
		name        string
		c           column.Column[toy]
		kind        column.Kind
		full, empty column.Value
	}{
		{"name", column.Of(key("name"), func(x toy) string { return x.name }), column.Text, column.Value{Text: "Bear"}, column.Value{}},
		{"grade", column.Of(key("grade"), func(x toy) grade { return x.grade }), column.Text, column.Value{Text: "a"}, column.Value{}},
		{"count", column.Of(key("count"), func(x toy) int32 { return x.count }), column.Integer, column.Value{Int: 3}, column.Value{}},
		{"stock", column.Of(key("stock"), func(x toy) uint8 { return x.stock }), column.Integer, column.Value{Int: 4}, column.Value{}},
		{"ratio", column.Of(key("ratio"), func(x toy) float64 { return x.ratio }), column.Number, column.Value{Num: .5}, column.Value{}},
		{"sold", column.Of(key("sold"), func(x toy) bool { return x.sold }), column.Bool, column.Value{Bool: true}, column.Value{}},
		{"at", column.Of(key("at"), func(x toy) time.Time { return x.at }), column.Time, column.Value{Time: at}, null},
		{"left", column.Of(key("left"), func(x toy) *int64 { return x.left }), column.Integer, column.Value{Int: 7}, null},
		{"shade", column.Of(key("shade"), func(x toy) *shade { return x.shade }), column.Enum, column.Value{Enum: red}, null},
		{"pick", column.Of(key("pick"), func(x toy) option.SelectOption { return x.pick }), column.Enum, column.Value{Enum: red}, null},
	} {
		if tc.c.Name != "toys."+tc.name || tc.c.Label.K() != tc.c.Name || tc.c.Kind != tc.kind {
			t.Errorf("%s: named %q, labelled %q, %v", tc.name, tc.c.Name, tc.c.Label.K(), tc.c.Kind)
		}
		if got := tc.c.Get(full); !reflect.DeepEqual(got, tc.full) {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.full)
		}
		if got := tc.c.Get(toy{}); got.Null != tc.empty.Null || !got.Null && !reflect.DeepEqual(got, tc.empty) {
			t.Errorf("%s of an empty row: %+v, want %+v", tc.name, got, tc.empty)
		}
	}
}

func TestOfPanics(t *testing.T) {
	name := func(x toy) string { return x.name }
	for what, declare := range map[string]func(){
		"no label":           func() { column.Of(nil, name) },
		"a label of no key":  func() { column.Of(option.Static("", "Name").Label(), name) },
		"a type of no kind":  func() { column.Of(i18n.Key("toys.x", "X"), func(x toy) toy { return x }) },
		"any":                func() { column.Of(i18n.Key("toys.x", "X"), func(x toy) any { return x.name }) },
		"a pointer's struct": func() { column.Of(i18n.Key("toys.x", "X"), func(x toy) *toy { return &x }) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: no panic", what)
				}
			}()
			declare()
		}()
	}
}
