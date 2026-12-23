-- The shop's tables and views (the fixture's second migration).

CREATE TABLE shop_customer (
  id bigint PRIMARY KEY,
  email text NOT NULL,
  id_kind id_kind NOT NULL,
  second_factor "2fa_method"
);
COMMENT ON TABLE shop_customer IS 'Customer';
COMMENT ON COLUMN shop_customer.email IS '  Where receipts go  ';

CREATE TABLE shop_order (
  id bigint PRIMARY KEY,
  customer_id bigint NOT NULL REFERENCES shop_customer (id),
  status order_status NOT NULL,
  payment payment_method,
  -- Starts with the prefix: stripped like a table name (zp does it too).
  shop_ref text NOT NULL,
  address_line2 text
);
-- White space only: the English text falls back to the readable name.
COMMENT ON COLUMN shop_order.shop_ref IS '   ';

CREATE TABLE shop_order_line (
  order_id bigint NOT NULL REFERENCES shop_order (id),
  line_no integer NOT NULL,
  title text NOT NULL,
  PRIMARY KEY (order_id, line_no)
);

-- No prefix: nothing to strip.
CREATE TABLE audit_log (
  id bigint PRIMARY KEY,
  happened_at timestamptz NOT NULL,
  what text NOT NULL
);

-- A view is listed with the tables.
CREATE VIEW shop_order_summary AS
  SELECT o.id, o.status, count(l.line_no) AS lines
  FROM shop_order o LEFT JOIN shop_order_line l ON l.order_id = o.id
  GROUP BY o.id, o.status;
COMMENT ON VIEW shop_order_summary IS 'Orders at a glance';

-- Listings (interface §4.3): every relation whose name ends in _view gets
-- a List<Type> method. A view with a nullable enum, a column named like a
-- keyword (order) and one named id, which sqlc spells ID.
CREATE VIEW shop_order_list_view AS
  SELECT o.id, o.status, o.payment, c.email, o.shop_ref AS "order"
  FROM shop_order o JOIN shop_customer c ON c.id = o.customer_id;

-- A table whose name ends in _view gets one too.
CREATE TABLE shop_page_view (
  id bigint PRIMARY KEY,
  path text NOT NULL,
  seen_at timestamptz NOT NULL
);

-- Column sets (interface §4.6, A4): a column of every kind, nullable and
-- not, arrays of text and of integers (A12), and those that no kind takes
-- (jsonb, interval, an array of arrays, of uuid, of real, and of "char", for
-- which sqlc has no Go type), which the set leaves out. gentest/shopptr reads
-- the same columns through sqlc's pointers and overrides (A5).
CREATE TABLE shop_kinds_view (
  id bigint PRIMARY KEY,
  name text NOT NULL,
  note varchar(40),
  ref uuid,
  small smallint NOT NULL,
  medium integer,
  ratio real,
  score double precision NOT NULL,
  price numeric(10, 2),
  active boolean,
  day date NOT NULL,
  at timestamp,
  seen timestamptz,
  span interval,
  state order_status,
  tags text[],
  sizes smallint[] NOT NULL DEFAULT '{}',
  meta jsonb,
  grid integer[][],
  refs uuid[],
  ratios real[],
  marks "char"[]
);

-- What other tables hold of a row, as arrays (A12): a customer's orders, as
-- integers, their references, as text, and their statuses, as an enum. A
-- customer with no order has empty orders and null statuses. sqlc needs the
-- casts: it can't tell an aggregate's type.
CREATE VIEW shop_customer_list_view AS
  SELECT c.id, c.email,
    ARRAY(SELECT o.id FROM shop_order o WHERE o.customer_id = c.id ORDER BY o.id)::bigint[] AS order_ids,
    ARRAY(SELECT o.shop_ref FROM shop_order o WHERE o.customer_id = c.id ORDER BY o.id)::text[] AS refs,
    (SELECT array_agg(o.status ORDER BY o.id) FROM shop_order o WHERE o.customer_id = c.id)::order_status[] AS statuses
  FROM shop_customer c;
