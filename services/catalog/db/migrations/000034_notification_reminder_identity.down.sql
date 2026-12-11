ALTER TABLE notification
    DROP CONSTRAINT notification_reminder_identity_check,
    DROP CONSTRAINT notification_reminder_days_check,
    DROP CONSTRAINT notification_release_revision_check,
    DROP COLUMN remind_before_days,
    DROP COLUMN release_revision;
