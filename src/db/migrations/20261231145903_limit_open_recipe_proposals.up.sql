UPDATE recipe_proposals older SET status = 'withdrawn', closed_at = NOW()
WHERE status = 'open' AND EXISTS (
    SELECT 1 FROM recipe_proposals newer
    WHERE newer.recipe_id = older.recipe_id
        AND newer.translation IS NOT DISTINCT FROM older.translation
        AND newer.proposer_id = older.proposer_id
        AND newer.status = 'open'
        AND newer.id > older.id
);

CREATE UNIQUE INDEX idx_recipe_proposals_one_open ON recipe_proposals (recipe_id, proposer_id, COALESCE(translation, '')) WHERE status = 'open';
