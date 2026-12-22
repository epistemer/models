-- The customers, each with the statuses of its orders as an array: a listing
-- keeps the customers who have a paid order with listing.Has. sqlc needs the
-- cast, since it can't tell an aggregate's type.
CREATE VIEW shop_customer_list_view AS
  SELECT c.id, c.full_name, c.email,
    ARRAY(SELECT DISTINCT o.status FROM shop_order o WHERE o.customer_id = c.id ORDER BY o.status)::order_status[] AS statuses
  FROM shop_customer c;
COMMENT ON VIEW shop_customer_list_view IS 'Customers';
