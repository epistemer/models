package shop_test

import (
	"testing"

	"github.com/epistemer/i18n"
	"github.com/epistemer/i18n/i18ntest"
	"github.com/epistemer/models/gentest/shop"
)

// translated is a translation of a label's text: anything but the text itself.
func translated(text string) string { return "ar: " + text }

// TestTranslations sets translations on generated keys and reads them back
// through Label(), the variables and L10n(path) (roadmap M2.3).
func TestTranslations(t *testing.T) {
	tr := i18ntest.New(t, i18n.Locale{Code: "en", NativeName: "English"})
	if err := tr.CreateLocale(i18n.Locale{Code: "ar", NativeName: "Arabic", RTL: true}); err != nil {
		t.Fatal(err)
	}
	for _, l := range []i18n.TKer{
		shop.OrderStatusPaid.Label(),
		shop.PaymentMethodValue4.Label(),
		shop.L10nOrderLine,
		shop.L10n("table.shop_order_summary"),
		shop.L10nOrder_Ref,
	} {
		if l == nil {
			continue // the table below says which one
		}
		if err := tr.Set("ar", l.K(), translated(l.T(t.Context()))); err != nil {
			t.Fatalf("Set(%q): %v", l.K(), err)
		}
	}
	ar := i18ntest.Context(t, tr, "ar")
	en := i18ntest.Context(t, tr, "en")

	for _, c := range []struct {
		name   string
		label  i18n.TKer
		key    string
		ar, en string
	}{
		{"enum value through Label", shop.OrderStatusPaid.Label(), "enum.order_status.paid", translated("Paid"), "Paid"},
		{"numbered duplicate", shop.PaymentMethodValue4.Label(), "enum.payment_method.pay_pal", translated("Pay Pal"), "Pay Pal"},
		{"the value it duplicates", shop.PaymentMethodPayPal.Label(), "enum.payment_method.pay-pal", "Pay Pal", "Pay Pal"},
		{"empty value", shop.PaymentMethodValue8.Label(), "enum.payment_method.", "", ""},
		{"table variable", shop.L10nOrderLine, "table.shop_order_line", translated("Order Line"), "Order Line"},
		{"view by path", shop.L10n("table.shop_order_summary"), "table.shop_order_summary", translated("Orders at a glance"), "Orders at a glance"},
		{"column by path", shop.L10n("table.shop_order.shop_ref"), "table.shop_order.Order_Ref", translated("Ref"), "Ref"},
		{"column variable", shop.L10nOrder_Ref, "table.shop_order.Order_Ref", translated("Ref"), "Ref"},
		{"commented column", shop.L10nCustomer_Email, "table.shop_customer.Customer_Email", "Where receipts go", "Where receipts go"},
	} {
		if c.label == nil {
			t.Errorf("%s: nil label", c.name)
			continue
		}
		if got := c.label.K(); got != c.key {
			t.Errorf("%s: key %q, want %q", c.name, got, c.key)
		}
		if got := c.label.T(ar); got != c.ar {
			t.Errorf("%s: ar %q, want %q", c.name, got, c.ar)
		}
		if got := c.label.T(en); got != c.en {
			t.Errorf("%s: en %q, want %q", c.name, got, c.en)
		}
	}

	if l := shop.OrderStatus("refunded").Label(); l != nil {
		t.Errorf("Label of a value OrderStatus doesn't have: %v, want nil", l.K())
	}
	if l := shop.NoValues("x").Label(); l != nil {
		t.Errorf("Label of an enum with no values: %v, want nil", l.K())
	}
	if l := shop.L10n("table.no_such_table"); l != nil {
		t.Errorf("L10n of an unknown path: %v, want nil", l.K())
	}
}
