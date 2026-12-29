DROP TRIGGER copy_job_recipe_link ON extraction_jobs;
DROP FUNCTION copy_job_recipe_link();

UPDATE extraction_jobs ej
SET recipe_id = r.id
FROM recipes r
WHERE r.extraction_job_id = ej.id;

ALTER TABLE recipes DROP COLUMN extraction_job_id;
