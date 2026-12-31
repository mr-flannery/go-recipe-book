ALTER TABLE translation_jobs
    ADD COLUMN created_at TIMESTAMP WITH TIME ZONE,
    -- NULL if the job was started by a change of the recipe, or if the user was deleted.
    ADD COLUMN requested_by INT REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN error_message TEXT NOT NULL DEFAULT '';

UPDATE translation_jobs SET created_at = updated_at;
ALTER TABLE translation_jobs ALTER COLUMN created_at SET NOT NULL;
