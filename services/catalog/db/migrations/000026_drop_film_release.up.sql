BEGIN;

ALTER TABLE IF EXISTS film_release RENAME TO film_release_archive;
ALTER TABLE IF EXISTS film_release_archive
    DROP CONSTRAINT IF EXISTS film_release_film_id_fkey,
    DROP CONSTRAINT IF EXISTS film_release_country_id_fkey;

COMMIT;
