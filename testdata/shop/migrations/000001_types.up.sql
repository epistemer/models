-- A toy shop, the fixture for models' generators (roadmap M1.2). Its names
-- exercise the naming rules of ADR 0001 (D4, D7, D9). The app's table prefix
-- is shop_.

-- Plain values.
CREATE TYPE order_status AS ENUM ('pending', 'paid', 'shipped');

-- sqlc's character replacement: -, / and : become _, anything else that
-- isn't an ASCII letter or digit goes. 'pay-pal' and 'pay_pal' replace to
-- the same name, so sqlc numbers the second (value_<index>). '!!' replaces
-- to nothing and is numbered too; 'value_5' then collides with the number
-- '!!' took, and is numbered again. 'café' loses its é. The empty value
-- (PostgreSQL allows one) is numbered like '!!'.
CREATE TYPE payment_method AS ENUM (
  'credit-card', 'bank/transfer', 'cash:on:delivery',
  'pay-pal', 'pay_pal', '!!', 'value_5', 'café', ''
);

-- The initialism id, in the type's name and in values.
CREATE TYPE id_kind AS ENUM ('id', 'user_id', 'uuid');

-- No values at all (PostgreSQL allows it): no labels, and a Label() that
-- always returns nil.
CREATE TYPE no_values AS ENUM ();

-- A name that starts with a digit gets a leading underscore in Go; digits
-- inside names.
CREATE TYPE "2fa_method" AS ENUM ('totp', 'sms', 'u2f', 'level_3');
