package column

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"

	"github.com/epistemer/models/listing"
	"github.com/epistemer/models/option"
)

// Only is a [listing.Filter] that knows whose rows it keeps, which the
// methods of a [Column] make (A14): [Column.Is], Not, From, To, Before and
// Has. A listing of other rows, or a table package's link to one, doesn't
// compile with it.
//
// They are for what a program asks. Each panics where it is written on a
// value that its column can't hold: one of another kind, a null, or an option
// that the column's enum doesn't have. What a person typed is a table
// package's to check.
//
// An Only keeps a copy of its value, so it stays what was asked when a variable
// that it was asked with changes.
type Only[R any] struct {
	_      [0]func(R) // an Only of other rows doesn't convert to it
	filter listing.Filter
	value  Value
}

// Filter is the filter alone, for a [listing.Query] written by hand.
func (o Only[R]) Filter() listing.Filter { return o.filter }

// Value is what the column is compared to, as a cell's value is, for a table
// package that writes it into an address.
func (o Only[R]) Value() Value { return o.value }

// Is keeps the rows whose column is v.
func (c Column[R]) Is(v any) Only[R] { return c.only("Is", listing.Eq, v) }

// Not keeps the rows whose column is something else than v. A null is neither
// v nor something else, so its row isn't kept.
func (c Column[R]) Not(v any) Only[R] { return c.only("Not", listing.Ne, v) }

// From keeps the rows whose column is v or more.
func (c Column[R]) From(v any) Only[R] { return c.only("From", listing.Ge, v) }

// To keeps the rows whose column is v or less.
func (c Column[R]) To(v any) Only[R] { return c.only("To", listing.Le, v) }

// Before keeps the rows whose column is less than v: the end of a period,
// which the next one begins with.
func (c Column[R]) Before(v any) Only[R] { return c.only("Before", listing.Lt, v) }

// Has keeps the rows whose column, of the kind [Many], holds v, one value of
// its Elem's kind.
func (c Column[R]) Has(v any) Only[R] { return c.only("Has", listing.Has, v) }

func (c Column[R]) only(what string, op listing.Op, v any) Only[R] {
	kind := c.Kind
	switch {
	case c.Name == "":
		panic(fmt.Sprintf("column: %s on a column with no name", what))
	case kind == Many && op != listing.Has:
		panic(fmt.Sprintf("column: %s on %q, which holds many values: ask what it Has", what, c.Name))
	case kind != Many && op == listing.Has:
		panic(fmt.Sprintf("column: Has on %q, which holds one value", c.Name))
	case kind == Many:
		kind = c.Elem
	}
	is, v := c.read(what, kind, v)
	return Only[R]{filter: listing.Filter{Column: c.Name, Op: op, Value: v}, value: is}
}

// read is v as a value of kind, and as the driver gets it: v itself, but for
// an option that isn't text, which is written as its value.
func (c Column[R]) read(what string, kind Kind, v any) (Value, any) {
	at := fmt.Sprintf("column: %s on %q", what, c.Name)
	own, ok := ownCopy(v)
	if !ok {
		panic(at + ": a null, which nothing equals")
	}
	v = own.Interface()
	if !own.Type().Implements(valuerType) && own.Addr().Type().Implements(valuerType) {
		v = own.Addr().Interface() // the driver has to find the method
	}
	o, isOption := own.Interface().(option.SelectOption)
	if !isOption {
		o, isOption = own.Addr().Interface().(option.SelectOption)
	}
	if kind != Enum || !isOption {
		as := kind
		if kind == Enum {
			as = Text // an option's value, or what the driver writes for one
		}
		is := readAs(at, as, own)
		if is.Null {
			panic(at + ": a null, which nothing equals")
		}
		if kind != Enum {
			refuseUnheld(at, kind, is, own)
			return is, v
		}
		o = option.Static(is.Text, is.Text)
	} else if own.Kind() != reflect.String || own.String() != o.Value() && !own.Type().Implements(valuerType) {
		v = o.Value() // the driver can't write it, or would write its other name
	}
	name := o.Value()
	if c.Options == nil { // a column built by hand need not say them
		return Value{Enum: o}, v
	}
	for _, has := range c.Options {
		if has.Value() == name {
			return Value{Enum: has}, v
		}
	}
	panic(fmt.Sprintf("%s: %q, which isn't one of its options", at, name))
}

// ownCopy is what v is or points to, copied to where nobody else writes: an
// Only is asked once, and its listing may run later. ok is false for a null.
func ownCopy(v any) (own reflect.Value, ok bool) {
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		rv = rv.Elem() // no Value for a nil one
	}
	if !rv.IsValid() {
		return own, false
	}
	own = reflect.New(rv.Type()).Elem()
	if rv.Kind() != reflect.Slice {
		own.Set(rv)
		return own, true
	}
	if rv.IsNil() {
		return own, false
	}
	own.Set(reflect.AppendSlice(reflect.MakeSlice(rv.Type(), 0, rv.Len()), rv))
	return own, true
}

// refuseUnheld panics on a value that a [Value] would hold as another one:
// digits that aren't a number, and an integer over int64's.
func refuseUnheld(at string, kind Kind, is Value, own reflect.Value) {
	writes := own.Addr().Type().Implements(valuerType)
	switch {
	case kind == Number && (is.Text != "" || own.Kind() == reflect.String && !writes):
		if _, err := strconv.ParseFloat(is.Text, 64); errors.Is(err, strconv.ErrSyntax) {
			panic(fmt.Sprintf("%s: %q, which isn't a number", at, is.Text))
		}
	case kind == Integer && own.CanUint() && !writes && own.Uint() > math.MaxInt64:
		panic(fmt.Sprintf("%s: %d, which is more than an integer holds", at, own.Uint()))
	}
}

// readAs reads rv as [Field] reads a field of its type.
func readAs(at string, kind Kind, rv reflect.Value) Value {
	defer func() {
		if r := recover(); r != nil {
			panic(fmt.Sprintf("%s: %v", at, r))
		}
	}()
	return resolveReflectReader(kind, rv.Type(), rv.Type())(rv)
}

// Where narrows a listing method to the rows that each of only keeps, besides
// what its Source asks (A14):
//
//	paid := column.Where(q.ListOrderView, models.OrderViewColumns.State.Is(models.OrderStatePaid))
//	rows, n, err := paid(ctx, listing.Query{Limit: 20})
//
// An Only of another view's column doesn't compile. Where panics without a
// listing method and on an Only that no column made, and what it returns
// panics on a nil Source, as the listing method does.
func Where[R any](list func(context.Context, listing.Source) ([]R, int64, error), only ...Only[R]) func(context.Context, listing.Source) ([]R, int64, error) {
	if list == nil {
		panic("column: Where needs a listing method")
	}
	narrow := make([]listing.Filter, len(only)) // a copy: the caller may reuse only
	for i, o := range only {
		if o.filter.Column == "" {
			panic("column: Where: an Only that asks nothing; a column's methods make one")
		}
		narrow[i] = o.filter
	}
	return func(ctx context.Context, src listing.Source) ([]R, int64, error) {
		if src == nil {
			_, _, _ = list(ctx, nil) // a generated method panics, and names itself
			panic("column: Where: src is nil")
		}
		q := src.ListingQuery()
		q.Filters = slices.Concat(q.Filters, narrow)
		return list(ctx, q)
	}
}
