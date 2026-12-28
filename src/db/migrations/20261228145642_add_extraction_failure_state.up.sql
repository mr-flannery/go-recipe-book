ALTER TABLE extraction_jobs
    ADD COLUMN failure_notified_at TIMESTAMP WITH TIME ZONE,
    ADD COLUMN failed_permanently BOOLEAN NOT NULL DEFAULT FALSE;

-- Users were already emailed about these, so daily retries must not email them again.
UPDATE extraction_jobs SET failure_notified_at = updated_at WHERE status = 'failed';

UPDATE extraction_jobs SET failed_permanently = TRUE
WHERE status = 'failed'
  AND (error_message LIKE '%extracted recipe has no title%'
    OR error_message LIKE '%failed to parse recipe JSON%'
    OR error_message LIKE '%invalid YouTube URL%'
    OR error_message LIKE '%invalid URL%');
