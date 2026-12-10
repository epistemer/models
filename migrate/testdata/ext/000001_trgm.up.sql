CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE TABLE note (body text);
CREATE INDEX note_body ON note USING gin (body gin_trgm_ops);
