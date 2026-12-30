DELETE FROM translation_jobs WHERE status = 'completed';
ALTER TABLE translation_jobs DROP COLUMN created_at, DROP COLUMN requested_by, DROP COLUMN error_message;
