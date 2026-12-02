BEGIN;

DO $$
BEGIN
    IF to_regclass(format('%I.film_release', current_schema())) IS NOT NULL THEN
        LOCK TABLE film_release IN ACCESS EXCLUSIVE MODE;
        CREATE TABLE IF NOT EXISTS film_release_archive (LIKE film_release INCLUDING ALL);
        ALTER TABLE film_release_archive
            ADD COLUMN IF NOT EXISTS in_last_snapshot boolean NOT NULL DEFAULT true;

        UPDATE film_release_archive SET in_last_snapshot = false WHERE in_last_snapshot;

        INSERT INTO film_release_archive (
            film_id, country_id, release_type, release_date, created_at, updated_at, in_last_snapshot
        )
        SELECT film_id, country_id, release_type, release_date, created_at, updated_at, true
        FROM film_release
        ON CONFLICT (film_id, country_id, release_type, release_date) DO UPDATE
        SET created_at = EXCLUDED.created_at,
            updated_at = EXCLUDED.updated_at,
            in_last_snapshot = true;

        DROP TABLE film_release;
    END IF;
END $$;

DO $$ BEGIN
 IF to_regclass(format('%I.film_release_archive',current_schema())) IS NOT NULL THEN
  EXECUTE 'CREATE OR REPLACE VIEW film_release AS SELECT film_id,country_id,release_type,release_date,created_at,updated_at FROM film_release_archive WHERE in_last_snapshot';
 END IF;
END $$;
COMMIT;
