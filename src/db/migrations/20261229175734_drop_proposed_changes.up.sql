-- The app never used this table. It is kept if it contains data after all, because
-- failing here would keep the app from starting.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM proposed_changes) THEN
        RAISE WARNING 'proposed_changes is not empty and was not dropped';
    ELSE
        DROP TABLE proposed_changes;
    END IF;
END $$;
