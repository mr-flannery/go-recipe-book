CREATE TABLE IF NOT EXISTS proposed_changes (
    id SERIAL PRIMARY KEY,
    recipe_id INT REFERENCES recipes(id),
    proposer_id INT REFERENCES users(id),
    title TEXT,
    ingredients_md TEXT,
    instructions_md TEXT,
    prep_time INT,
    cook_time INT,
    calories INT,
    image BYTEA,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    status TEXT CHECK (status IN ('pending', 'accepted', 'rejected'))
);
