-- What the check of the translation still complains about.
ALTER TABLE recipe_translations ADD COLUMN mistakes JSONB NOT NULL DEFAULT '[]';

-- Every answer of the LLM, so that wrong translations can be explained later.
CREATE TABLE translation_tries (
    id SERIAL PRIMARY KEY,
    recipe_id INT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    language VARCHAR(10) NOT NULL,
    requested_at TIMESTAMP WITH TIME ZONE NOT NULL,
    attempt INT NOT NULL,
    is_correction BOOLEAN NOT NULL,
    model TEXT NOT NULL,
    -- The original can change later, so this is the version that was translated.
    original JSONB NOT NULL,
    translated JSONB NOT NULL,
    mistakes JSONB NOT NULL,
    used_parts JSONB NOT NULL,
    error_message TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE INDEX idx_translation_tries_recipe ON translation_tries (recipe_id, language, id);
