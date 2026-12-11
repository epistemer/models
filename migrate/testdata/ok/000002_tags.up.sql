CREATE TABLE tag (item_id bigint NOT NULL REFERENCES item (id), name text NOT NULL);
CREATE INDEX tag_name ON tag (name);
