-- name: ListOrders :many
SELECT * FROM shop_order ORDER BY placed_at DESC;

-- name: AddCustomer :exec
INSERT INTO shop_customer (id, email, full_name) VALUES ($1, $2, $3);

-- name: AddOrder :exec
INSERT INTO shop_order (id, customer_id, status, placed_at) VALUES ($1, $2, $3, $4);

-- Its name ends in Report, so models' views generator gives it a column
-- set, OrdersReportColumns.
-- name: OrdersReport :many
SELECT placed_at::date AS day, count(*) AS orders, count(*) FILTER (WHERE status = 'paid') AS paid
FROM shop_order
WHERE placed_at >= sqlc.arg(since) AND placed_at < sqlc.arg(until)
GROUP BY day
ORDER BY day;

-- name: AddVisit :exec
INSERT INTO shop_visit (day, seen_at, page)
VALUES ((sqlc.arg(seen_at)::timestamptz AT TIME ZONE 'UTC')::date, sqlc.arg(seen_at)::timestamptz, sqlc.arg(page));

-- name: VisitsReport :many
SELECT page, count(*) AS visits FROM shop_visit
WHERE day >= sqlc.arg(since) AND day < sqlc.arg(until) GROUP BY page ORDER BY visits DESC, page;
