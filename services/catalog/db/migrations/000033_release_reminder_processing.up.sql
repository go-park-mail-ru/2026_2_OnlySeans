CREATE TABLE release_reminder_processing (
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    release_revision bigint NOT NULL,
    remind_before_days smallint NOT NULL,
    processed_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT release_reminder_processing_pkey
        PRIMARY KEY (account_id, film_id, release_revision, remind_before_days),
    CONSTRAINT release_reminder_processing_account_fkey
        FOREIGN KEY (account_id) REFERENCES account (id) ON DELETE CASCADE,
    CONSTRAINT release_reminder_processing_film_fkey
        FOREIGN KEY (film_id) REFERENCES film (id) ON DELETE CASCADE,
    CONSTRAINT release_reminder_processing_revision_check CHECK (release_revision >= 0),
    CONSTRAINT release_reminder_processing_days_check CHECK (remind_before_days BETWEEN 0 AND 30)
);
