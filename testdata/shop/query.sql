-- name: GetOrder :one
SELECT * FROM shop_order WHERE id = $1;

-- name: ListOrderLines :many
SELECT * FROM shop_order_line WHERE order_id = $1 ORDER BY line_no;

-- name: OrderSummaries :many
SELECT * FROM shop_order_summary;

-- A report (interface §4.3, A10) of every kind, null and not. sqlc types
-- sum() as bigint and max() as anyarray, so a sum of prices is cast, and
-- latest, which isn't, is left out of the column set. total is null for a
-- group with no price.
-- name: KindsReport :many
SELECT k.day, k.name, k.note, k.ref, k.state, k.price, k.active, k.at, k.seen,
  count(*) AS lines,
  sum(k.small) AS units,
  sum(k.id)::numeric AS ids,
  sum(k.price)::numeric AS total,
  coalesce(sum(k.price), 0)::numeric AS shop_paid,
  avg(k.score) AS score,
  max(k.at) AS latest
FROM shop_kinds_view k
WHERE k.day BETWEEN sqlc.arg(first_day) AND sqlc.arg(last_day)
GROUP BY k.day, k.name, k.note, k.ref, k.state, k.price, k.active, k.at, k.seen
ORDER BY k.day, k.name;

-- A report of exactly a view's columns: sqlc returns the view's own struct.
-- name: OrderSummaryReport :many
SELECT * FROM shop_order_summary WHERE id >= sqlc.arg(first_id) ORDER BY id;

-- Not a report: one row.
-- name: LatestReport :one
SELECT id, status FROM shop_order ORDER BY id DESC LIMIT 1;
