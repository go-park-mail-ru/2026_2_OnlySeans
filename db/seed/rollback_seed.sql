\set ON_ERROR_STOP on
BEGIN;
SELECT pg_advisory_xact_lock(2026020008);
CREATE TABLE IF NOT EXISTS dev_seed_versions (version integer PRIMARY KEY);
SELECT EXISTS (SELECT 1 FROM dev_seed_versions WHERE version = 1) AS applied \gset
\if :applied
\ir seed_keys.sql
\ir guard_seed_rollback.sql
\ir 000014_real_posters.down.sql
\ir 000013_catalog_content.down.sql
\ir 000011_seed_analytics.down.sql
\ir 000008_seed.down.sql

DO $$
DECLARE
    guarded record;
BEGIN
    FOR guarded IN SELECT target FROM seed_guarded_tables LOOP
        EXECUTE format('DROP TRIGGER a_dev_seed_guard ON %s', guarded.target);
    END LOOP;
END;
$$;
DROP TRIGGER a_dev_seed_skip_object_deletion ON object_deletion_queue;

DELETE FROM dev_seed_poster_order WHERE version = 1;
DELETE FROM dev_seed_rows WHERE version = 1;
DELETE FROM dev_seed_versions WHERE version = 1;
\endif
COMMIT;
