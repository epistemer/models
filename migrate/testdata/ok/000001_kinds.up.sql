CREATE TYPE kind AS ENUM ('talk', 'workshop');
CREATE TABLE item (id bigint PRIMARY KEY, kind kind NOT NULL, title text NOT NULL);
