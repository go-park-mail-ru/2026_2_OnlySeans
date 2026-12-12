BEGIN;
ALTER TABLE film_location
    DROP COLUMN country,
    DROP COLUMN visitable,
    DROP COLUMN category;
DO $$ BEGIN
    IF to_regclass('calendar_schema_migrations') IS NOT NULL THEN
        DELETE FROM calendar_schema_migrations WHERE version = 42;
    END IF;
END $$;
COMMIT;
