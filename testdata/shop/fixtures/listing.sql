-- The rows gentest's listing tests read (migratetest.Fixtures).
INSERT INTO shop_customer (id, email, id_kind) VALUES
  (1, 'ann@example.com', 'id'), (2, 'bob_50%@example.com', 'uuid'),
  (3, 'cleo@example.com', 'id'); -- no orders
INSERT INTO shop_order (id, customer_id, status, payment, shop_ref) VALUES
  (10, 1, 'paid', 'pay-pal', 'r-10'),
  (11, 1, 'pending', NULL, 'r-11'),
  (12, 2, 'paid', 'cash:on:delivery', 'r-12'),
  (13, 2, 'shipped', 'pay_pal', 'r-13'),
  (14, 2, 'paid', '', 'r-14');
INSERT INTO shop_page_view (id, path, seen_at) VALUES
  (1, '/', '2026-11-01T10:00:00Z'), (2, '/orders', '2026-11-02T10:00:00Z');
