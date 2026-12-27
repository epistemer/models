# Example: a shop

An app whose models sqlc generates, with models' and i18n's generators run
by genx. It is interface §2 as an app writes it:

| File | What it is |
|------|------------|
| [sqlc.yaml](sqlc.yaml) | sqlc's config: Go models (pointers for null types, `time.Time` overrides) and the request as JSON, both into `models/` |
| [genx.yaml](genx.yaml) | sqlc as a producer, then `labels`, `enums`, `views`, `pgx` and `tables` with `table_prefix: shop_`, then i18n's `labels` |
| [tools.go](tools.go) | The blank imports that keep models and i18n required |
| [db/migrations/](db/migrations/) | The schema as golang-migrate files, also sqlc's `schema:`; `shop_order_list_view` ends in `_view`, so it gets `ListShopOrderListView`, and `shop_customer_list_view` holds the statuses of a customer's orders as an array, and `shop_visit` is split by week, with models' `partition` |
| [db/db.go](db/db.go) | The migrations, embedded for models' `migrate` |
| [db/query.sql](db/query.sql) | The queries; `OrdersReport` is a `:many` query whose name ends in `Report`, so it gets `OrdersReportColumns` |
| [main.go](main.go) | Prints labels and, with `DATABASE_URL` set, migrates the database, seeds a demo shop once and prints a page of paid orders, and the customers who have one, through listings and the orders per day through `OrdersReportColumns`; its `go:generate` runs genx |
| [main_test.go](main_test.go) | `genx check` from a test, and a translation shown through the labels |
| [db_test.go](db_test.go) | With `MODELS_TEST_DATABASE_URL`: the migrations' round trip, the seed applied once and the filter on an array (`migratetest`), the visits' partitions and a report that opens one of them (`partitiontest`) |

```bash
go generate ./... && go run .
```

With an empty PostgreSQL database (the app migrates and seeds it; run it
again and the seed is skipped):

```bash
DATABASE_URL=postgres://localhost/shop go run .
```

The module requires models through a `replace` to the repository's root,
so it always tests the current generators.
