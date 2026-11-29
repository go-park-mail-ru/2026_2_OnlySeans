BEGIN;

DROP INDEX IF EXISTS account_username_lower_key;
DROP INDEX IF EXISTS account_email_lower_key;

DO $$
BEGIN
    IF to_regclass(format('%I.calendar_schema_migrations', current_schema())) IS NOT NULL THEN
        DELETE FROM calendar_schema_migrations WHERE version=25;
    END IF;
END $$;

COMMIT;
