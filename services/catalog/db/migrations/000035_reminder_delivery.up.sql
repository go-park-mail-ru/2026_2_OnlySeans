ALTER TABLE notification ADD COLUMN superseded_at timestamptz;

DROP INDEX notification_release_once_idx;
CREATE UNIQUE INDEX notification_release_once_idx
    ON notification(account_id,film_id,notification_type)
    WHERE film_id IS NOT NULL AND release_revision IS NULL;
CREATE UNIQUE INDEX notification_release_identity_idx
    ON notification(account_id,film_id,notification_type,release_revision,remind_before_days)
    WHERE film_id IS NOT NULL AND release_revision IS NOT NULL;
