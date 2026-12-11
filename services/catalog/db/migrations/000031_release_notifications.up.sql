CREATE TABLE release_subscription_reminder (
    account_id               bigint      NOT NULL,
    film_id                  bigint      NOT NULL,
    remind_before_days       smallint  NOT NULL,
    CONSTRAINT release_reminder_pkey PRIMARY KEY (account_id, film_id, remind_before_days),
    CONSTRAINT release_reminder_account_id_fkey FOREIGN KEY (account_id, film_id)
        REFERENCES release_subscription (account_id, film_id) ON DELETE CASCADE,

    CHECK (remind_before_days >= 0 AND remind_before_days <= 30)
);

COMMENT ON TABLE release_subscription_reminder IS 'Напоминания о выходе фильмов.';

INSERT INTO release_subscription_reminder (account_id, film_id, remind_before_days)
SELECT account_id, film_id, remind_before_days FROM release_subscription
CROSS JOIN (VALUES (7), (3)) AS days(remind_before_days);
