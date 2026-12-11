ALTER TABLE notification
    DROP CONSTRAINT notification_display_lifetime_check,
    DROP COLUMN first_shown_at,
    DROP COLUMN expires_at,
    DROP COLUMN dismissed_at;
