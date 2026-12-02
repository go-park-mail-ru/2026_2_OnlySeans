BEGIN;

LOCK TABLE account IN SHARE MODE;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM account GROUP BY lower(email) HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'account email values must be unique ignoring case';
    END IF;
    IF EXISTS (SELECT 1 FROM account GROUP BY lower(username) HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'account username values must be unique ignoring case';
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS account_email_lower_key ON account (lower(email));
CREATE UNIQUE INDEX IF NOT EXISTS account_username_lower_key ON account (lower(username));

COMMIT;
