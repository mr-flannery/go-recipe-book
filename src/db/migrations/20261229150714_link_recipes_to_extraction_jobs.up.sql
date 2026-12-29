ALTER TABLE recipes
    ADD COLUMN extraction_job_id INTEGER UNIQUE REFERENCES extraction_jobs(id) ON DELETE SET NULL;

-- extraction_jobs.recipe_id is replaced by the column above. During a deploy, the previous
-- version still finishes running jobs and only sets recipe_id, so this trigger copies it.
-- Drop recipe_id, the trigger and the function together once that version is gone.
CREATE FUNCTION copy_job_recipe_link() RETURNS TRIGGER AS $$
BEGIN
    UPDATE recipes SET extraction_job_id = NEW.id
    WHERE id = NEW.recipe_id
      AND extraction_job_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM recipes WHERE extraction_job_id = NEW.id);
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER copy_job_recipe_link
    AFTER UPDATE OF recipe_id ON extraction_jobs
    FOR EACH ROW WHEN (NEW.recipe_id IS NOT NULL)
    EXECUTE FUNCTION copy_job_recipe_link();

-- Nothing prevented several jobs from pointing to the same recipe. The first one gets the link.
UPDATE recipes r
SET extraction_job_id = first_job.id
FROM (
    SELECT recipe_id, MIN(id) AS id
    FROM extraction_jobs
    WHERE recipe_id IS NOT NULL
    GROUP BY recipe_id
) first_job
WHERE r.id = first_job.recipe_id;
