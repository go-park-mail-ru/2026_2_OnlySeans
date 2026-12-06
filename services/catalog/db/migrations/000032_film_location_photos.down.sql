BEGIN;
DROP TRIGGER film_location_sync_photo ON film_location;
DROP FUNCTION sync_film_location_photo();
DROP TABLE film_location_photo;
DO $$ BEGIN
    IF to_regclass('calendar_schema_migrations') IS NOT NULL THEN
        DELETE FROM calendar_schema_migrations WHERE version = 32;
    END IF;
END $$;
COMMIT;
