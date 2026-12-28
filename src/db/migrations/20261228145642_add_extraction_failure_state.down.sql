ALTER TABLE extraction_jobs
    DROP COLUMN IF EXISTS failure_notified_at,
    DROP COLUMN IF EXISTS failed_permanently;
