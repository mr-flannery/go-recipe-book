-- NULL means that nobody has chosen the language, so it is detected from the texts.
ALTER TABLE recipes ADD COLUMN language VARCHAR(10);

CREATE TABLE recipe_translations (
    recipe_id INT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    language VARCHAR(10) NOT NULL,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    ingredients_md TEXT NOT NULL,
    instructions_md TEXT NOT NULL,
    -- Fingerprint of the original texts that the translation belongs to.
    source_fingerprint TEXT NOT NULL,
    is_edited BOOLEAN NOT NULL,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (recipe_id, language)
);

CREATE TABLE translation_jobs (
    recipe_id INT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    language VARCHAR(10) NOT NULL,
    status VARCHAR(20) NOT NULL,
    attempt_count INT NOT NULL,
    retry_after TIMESTAMP WITH TIME ZONE,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
    PRIMARY KEY (recipe_id, language)
);
