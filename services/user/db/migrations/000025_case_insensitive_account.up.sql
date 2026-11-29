BEGIN;

CREATE UNIQUE INDEX IF NOT EXISTS account_email_lower_key ON account (lower(email));
CREATE UNIQUE INDEX IF NOT EXISTS account_username_lower_key ON account (lower(username));

COMMIT;
