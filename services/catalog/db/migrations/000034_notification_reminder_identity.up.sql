ALTER TABLE notification
    ADD COLUMN release_revision bigint,
    ADD COLUMN remind_before_days smallint,
    ADD CONSTRAINT notification_release_revision_check CHECK (release_revision >= 0),
    ADD CONSTRAINT notification_reminder_days_check CHECK (remind_before_days BETWEEN 0 AND 30),
    ADD CONSTRAINT notification_reminder_identity_check CHECK (
        (release_revision IS NULL AND remind_before_days IS NULL)
        OR (release_revision IS NOT NULL AND remind_before_days IS NOT NULL)
    );
