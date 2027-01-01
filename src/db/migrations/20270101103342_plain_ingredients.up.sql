-- Replaces @ingredient{flour|2 cups} by "2 cups flour".
-- The old texts are not kept. For production, they are in the backup from 2027-01-01,
-- db-backups/backup-20270101-111909.sql.gz. See "Database Backups" in the README.
CREATE FUNCTION pg_temp.plain(text TEXT) RETURNS TEXT LANGUAGE sql IMMUTABLE AS $$
    SELECT regexp_replace(text, '@ingredient\{ *([^|{}\n]*[^|{}\n ]) *\| *([^}\n]*[^}\n ]) *\}', '\2 \1', 'g')
$$;

-- Same as Texts.Fingerprint in src/recipes/translation.go.
CREATE FUNCTION pg_temp.fingerprint(title TEXT, description TEXT, ingredients TEXT, instructions TEXT) RETURNS TEXT LANGUAGE sql IMMUTABLE AS $$
    SELECT encode(sha256(
        convert_to(replace(title, E'\r\n', E'\n'), 'UTF8') || '\x00'::bytea ||
        convert_to(replace(description, E'\r\n', E'\n'), 'UTF8') || '\x00'::bytea ||
        convert_to(replace(ingredients, E'\r\n', E'\n'), 'UTF8') || '\x00'::bytea ||
        convert_to(replace(instructions, E'\r\n', E'\n'), 'UTF8')), 'hex')
$$;

-- Translations that are up to date have to stay so, or the next time an author saves the recipe they
-- would be replaced. This needs the texts from before the change.
UPDATE recipe_translations t
SET source_fingerprint = pg_temp.fingerprint(r.title, pg_temp.plain(COALESCE(r.description, '')), pg_temp.plain(r.ingredients_md), pg_temp.plain(r.instructions_md))
FROM recipes r
WHERE r.id = t.recipe_id
    AND t.source_fingerprint = pg_temp.fingerprint(r.title, COALESCE(r.description, ''), r.ingredients_md, r.instructions_md);

UPDATE recipes
SET description = pg_temp.plain(description), ingredients_md = pg_temp.plain(ingredients_md), instructions_md = pg_temp.plain(instructions_md)
WHERE concat(description, ingredients_md, instructions_md) LIKE '%@ingredient{%';

UPDATE recipe_translations
SET description = pg_temp.plain(description), ingredients_md = pg_temp.plain(ingredients_md), instructions_md = pg_temp.plain(instructions_md)
WHERE concat(description, ingredients_md, instructions_md) LIKE '%@ingredient{%';

CREATE FUNCTION pg_temp.plain_version(version JSONB) RETURNS JSONB LANGUAGE sql IMMUTABLE AS $$
    SELECT version || COALESCE(
        (SELECT jsonb_object_agg(key, pg_temp.plain(value)) FROM jsonb_each_text(version)
         WHERE key IN ('Description', 'IngredientsMD', 'InstructionsMD')), '{}')
$$;

UPDATE recipe_proposals
SET base = pg_temp.plain_version(base), proposed = pg_temp.plain_version(proposed)
WHERE concat(base, proposed) LIKE '%@ingredient{%';
