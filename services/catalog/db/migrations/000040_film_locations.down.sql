BEGIN;
DROP TABLE film_location;
DO $$ BEGIN
    IF to_regclass('calendar_schema_migrations') IS NOT NULL THEN
        DELETE FROM calendar_schema_migrations WHERE version = 40;
    END IF;
END $$;
COMMIT;
