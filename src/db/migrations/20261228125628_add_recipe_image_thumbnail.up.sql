-- image_thumbnail: NULL means not generated yet (generated on first request),
-- empty means no useful thumbnail exists and the original is served instead.
-- image_updated_at: NULL for images stored before this migration, which use
-- created_at as their version. Both columns are nullable without a default, so
-- adding them does not rewrite the table.
ALTER TABLE recipes ADD COLUMN image_thumbnail BYTEA;
ALTER TABLE recipes ADD COLUMN image_updated_at TIMESTAMP WITH TIME ZONE;
