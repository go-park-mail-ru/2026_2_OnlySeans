DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM notification WHERE film_id IS NOT NULL
        GROUP BY account_id,film_id,notification_type HAVING count(*)>1) THEN
        RAISE EXCEPTION 'cannot restore legacy uniqueness: multiple reminder notifications exist';
    END IF;
END $$;
DROP INDEX notification_release_identity_idx;
DROP INDEX notification_release_once_idx;
CREATE UNIQUE INDEX notification_release_once_idx
    ON notification(account_id,film_id,notification_type) WHERE film_id IS NOT NULL;
ALTER TABLE notification DROP COLUMN superseded_at;
