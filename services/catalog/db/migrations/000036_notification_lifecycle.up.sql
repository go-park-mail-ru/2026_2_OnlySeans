ALTER TABLE notification
    ADD COLUMN first_shown_at timestamptz,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN dismissed_at timestamptz,
    ADD CONSTRAINT notification_display_lifetime_check CHECK (
        (first_shown_at IS NULL AND expires_at IS NULL)
        OR (first_shown_at IS NOT NULL AND expires_at IS NOT NULL
            AND expires_at = first_shown_at + interval '10 hours')
    );
