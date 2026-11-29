BEGIN;

DROP INDEX IF EXISTS account_username_lower_key;
DROP INDEX IF EXISTS account_email_lower_key;

COMMIT;
