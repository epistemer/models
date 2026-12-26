package table_test

import (
	"fmt"
	"testing"

	"github.com/epistemer/models/table"
)

func TestName(t *testing.T) {
	orders := table.Of("orders")
	if orders.String() != "orders" || fmt.Sprint(orders) != "orders" {
		t.Errorf("%q, %v", orders.String(), orders)
	}
	// Names compare, so one can be a map's key.
	if orders != table.Of("orders") || orders == table.Of("order_lines") || (table.Name{}) == orders {
		t.Error("two names of one table differ, or two of two tables don't")
	}
}
