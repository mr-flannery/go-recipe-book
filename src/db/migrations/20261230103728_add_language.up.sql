-- NULL means that the user hasn't chosen a language, so the browser decides.
ALTER TABLE users ADD COLUMN IF NOT EXISTS language VARCHAR(10);
ALTER TABLE registration_requests ADD COLUMN IF NOT EXISTS language VARCHAR(10);
