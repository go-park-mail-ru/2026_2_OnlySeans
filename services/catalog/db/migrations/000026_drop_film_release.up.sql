BEGIN;

DO $$
BEGIN
    IF to_regclass(format('%I.film_release', current_schema())) IS NOT NULL THEN
        LOCK TABLE film_release IN ACCESS EXCLUSIVE MODE;
        CREATE TABLE IF NOT EXISTS film_release_archive (LIKE film_release INCLUDING ALL);

        INSERT INTO film_release_archive (film_id, country_id, release_type, release_date, created_at, updated_at)
        SELECT film_id, country_id, release_type, release_date, created_at, updated_at
        FROM film_release
        ON CONFLICT (film_id, country_id, release_type, release_date) DO UPDATE
        SET created_at = EXCLUDED.created_at, updated_at = EXCLUDED.updated_at;

        DROP TABLE film_release;
    END IF;
END $$;

COMMIT;
