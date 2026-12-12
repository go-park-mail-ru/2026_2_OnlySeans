BEGIN;
DROP TABLE film_location_photo;
DO $$ BEGIN
    IF to_regclass('calendar_schema_migrations') IS NOT NULL THEN
        DELETE FROM calendar_schema_migrations WHERE version = 41;
    END IF;
END $$;
COMMIT;
