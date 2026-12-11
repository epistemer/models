package shop_test

import (
	"os"
	"slices"
	"testing"

	"github.com/epistemer/models/gentest/shop"
	"github.com/epistemer/models/migrate/migratetest"
)

func TestRegisterTypes(t *testing.T) {
	ctx := t.Context()
	pool := migratetest.Pool(t, os.Getenv("MODELS_TEST_DATABASE_URL"), os.DirFS("../../testdata/shop/migrations"))
	c, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Release()
	conn := c.Conn()

	want := []shop.OrderStatus{shop.OrderStatusPaid, shop.OrderStatusShipped}
	var got []shop.OrderStatus
	if err := conn.QueryRow(ctx, "SELECT $1::order_status[]", want).Scan(&got); err == nil {
		t.Fatalf("encoding []OrderStatus without RegisterTypes unexpectedly succeeded: %v", got)
	}

	if err := shop.RegisterTypes(ctx, conn); err != nil {
		t.Fatal(err)
	}
	got = nil
	if err := conn.QueryRow(ctx, "SELECT $1::order_status[]", want).Scan(&got); err != nil {
		t.Fatalf("after RegisterTypes: %v", err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
