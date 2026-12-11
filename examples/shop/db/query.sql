-- name: ListOrders :many
SELECT * FROM shop_order ORDER BY placed_at DESC;

-- name: AddCustomer :exec
INSERT INTO shop_customer (id, email, full_name) VALUES ($1, $2, $3);

-- name: AddOrder :exec
INSERT INTO shop_order (id, customer_id, status, placed_at) VALUES ($1, $2, $3, $4);
