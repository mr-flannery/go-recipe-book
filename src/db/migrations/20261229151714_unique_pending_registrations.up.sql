-- Keeps the previous version from adding duplicates during a deploy.
LOCK TABLE registration_requests IN SHARE ROW EXCLUSIVE MODE;

-- Keeps the oldest of several pending requests with the same username or email.
-- This goes row by row, because a rejected request must not cause further rejections.
DO $$
DECLARE
    request RECORD;
BEGIN
    FOR request IN
        SELECT id, username, email FROM registration_requests
        WHERE status = 'pending'
        ORDER BY requested_at NULLS LAST, id
    LOOP
        UPDATE registration_requests
        SET status = 'rejected', reviewed_at = NOW()
        WHERE status = 'pending'
          AND id <> request.id
          AND (username = request.username OR email = request.email)
          AND EXISTS (SELECT 1 FROM registration_requests WHERE id = request.id AND status = 'pending');
    END LOOP;
END $$;

CREATE UNIQUE INDEX idx_registration_requests_pending_username ON registration_requests (username) WHERE status = 'pending';
CREATE UNIQUE INDEX idx_registration_requests_pending_email ON registration_requests (email) WHERE status = 'pending';
