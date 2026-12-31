CREATE TABLE recipe_proposals (
    id SERIAL PRIMARY KEY,
    recipe_id INT NOT NULL REFERENCES recipes(id) ON DELETE CASCADE,
    -- Language of the translation that should change, or NULL for the original.
    translation VARCHAR(10),
    proposer_id INT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL,
    -- The version that the proposer has changed. The recipe can change until someone decides.
    base JSONB NOT NULL,
    proposed JSONB NOT NULL,
    image_change VARCHAR(20) NOT NULL,
    image BYTEA,
    message TEXT NOT NULL,
    answer TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL,
    closed_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX idx_recipe_proposals_recipe ON recipe_proposals (recipe_id, status);
CREATE INDEX idx_recipe_proposals_proposer ON recipe_proposals (proposer_id);
