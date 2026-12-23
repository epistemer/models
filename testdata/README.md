# Fixtures

sqlc's codegen requests for two public toy schemas (roadmap M1.2). The
generators' tests read them as `sqlc.request/v1` files; nothing here comes
from zp.

| Directory | Schema | Request |
|-----------|--------|---------|
| [shop](shop/migrations/) | Two migrations (types, then tables and views), and a [fixture](shop/fixtures/listing.sql) of rows for gentest's listing tests. Five enums (one with no values), six tables (five with the prefix `shop_`), three views, comments | `shop/request.json` |
| [plain](plain/schema.sql) | One table, no enums, no prefix | `plain/request.json` |
| [sqlc](sqlc/go.mod) | A nested module that pins sqlc v1.29.0 as a tool, so the root module doesn't depend on it | – |

Each request is 2.1 MB, most of it `pg_catalog` and `information_schema`,
and about 40 KB gzipped. The files are named `request.json` because
`.gitignore` keeps every `codegen_request.json` out.

## Regenerating

sqlc v1.29.0 parses SQL in WebAssembly, so it needs no cgo. From
`testdata/sqlc`:

```bash
go tool sqlc generate -f ../shop/sqlc.yaml && go tool sqlc generate -f ../plain/sqlc.yaml
```

CI's `fixtures` job does the same on Linux, macOS and Windows and fails if
a request changed, so sqlc writes the same bytes on all three. Two runs
give the same bytes too.

## What `shop` covers

Checked on 2026-11-14 (the reports on 2026-12-22) against sqlc's own Go output for the schema, which
the spike's generators matched constant for constant (19 of 19) and which
passes `go vet` with them. With `table_prefix: shop_`:

Enum rows give sqlc's constant; the label's variable is `L10n` plus it.
Table rows give the label's key, variable, path or text, as named.

| Case | In the schema | Expected |
|------|---------------|----------|
| Plain values | `order_status`: `pending`, `paid`, `shipped` | `OrderStatusPending`, `OrderStatusPaid`, `OrderStatusShipped` |
| sqlc's replacement | `payment_method`: `credit-card`, `bank/transfer`, `cash:on:delivery` | `PaymentMethodCreditCard`, `…BankTransfer`, `…CashOnDelivery` |
| A duplicate after replacement | `pay-pal` (index 3), `pay_pal` (index 4) | `PaymentMethodPayPal`, `PaymentMethodValue4` |
| Nothing left after replacement | `!!` (index 5) | `PaymentMethodValue5` |
| A value that collides with a number | `value_5` (index 6) | `PaymentMethodValue6` |
| A character outside ASCII in a value | `caf§` | `PaymentMethodCaf`; the key keeps `caf§` |
| An empty value | `''` (index 8) | `PaymentMethodValue8`; key `enum.payment_method.`, empty text |
| An enum with no values | `no_values` | type `NoValues`, no labels; its `Label()` always returns nil |
| The initialism `id` | type `id_kind`, values `id`, `user_id`, `uuid` | `IDKind`, `IDKindID`, `IDKindUserID`, `IDKindUuid` |
| A leading digit in a type | `2fa_method` | type `_2faMethod`, constant `_2faMethodTotp` |
| Digits inside names | values `u2f`, `level_3`; column `shop_order.address_line2` | `_2faMethodU2f`, `_2faMethodLevel3`; key `table.shop_order.Order_AddressLine2` |
| The prefix on tables | `shop_order_line` | key `table.shop_order_line`, variable `L10nOrderLine`, text `Order Line` |
| The prefix on a column | `shop_order.shop_ref` | key `table.shop_order.Order_Ref`, path `table.shop_order.shop_ref` |
| No prefix | `audit_log` | `L10nAuditLog`, `Audit Log` |
| zp's casing, not sqlc's | `shop_order.customer_id` | key `table.shop_order.Order_CustomerId`, variable `L10nOrder_CustomerId` (sqlc's field is `CustomerID`) |
| A table comment | `shop_customer` | text `Customer` |
| A column comment with spaces around it | `shop_customer.email` | text `Where receipts go` |
| A comment of white space only | `shop_order.shop_ref` | text `Ref` |
| A view, with a comment | `shop_order_summary` | key `table.shop_order_summary`, text `Orders at a glance` |
| A view whose name ends in `_view`, with a nullable enum and a column named `order` | `shop_order_list_view` | method `ListShopOrderListView`, fields `ID` and `Order` (interface §4.3) |
| A column of every kind, nullable and not, arrays of text and integers (A12), and six no kind takes | `shop_kinds_view`, with `timestamptz` and `interval` since A5 | `ShopKindsViewColumns`; `gentest/shopptr` reads it through sqlc's pointers and overrides |
| Arrays that a view works out, of integers, text and an enum (A12) | `shop_customer_list_view` | `ShopCustomerListViewColumns`, with kind `Many` |
| A table whose name ends in `_view` | `shop_page_view` | method `ListShopPageView` |
| A report (A10) of every kind, with a cast sum that can be null, `count(*)`, a column with the prefix and one sqlc gives no type | query `KindsReport` | `KindsReportColumns`, without `latest (anyarray)`; key `table.kinds_report.KindsReport_Paid` for `shop_paid` |
| A report of exactly a view's columns | query `OrderSummaryReport` | its rows are `ShopOrderSummary` |
| A query named like a report that returns one row | query `LatestReport`, `:one` | nothing |

The refusals (another schema, two requests, duplicates, an empty name after
the prefix, a Go name starting with `L10n`, an enum name outside ASCII) are
tested on small requests written for each test (M2.1), not here.
