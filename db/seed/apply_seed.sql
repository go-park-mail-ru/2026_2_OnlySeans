\set ON_ERROR_STOP on
BEGIN;
SELECT pg_advisory_xact_lock(2026020008);
CREATE TABLE IF NOT EXISTS dev_seed_versions (version integer PRIMARY KEY);
SELECT EXISTS (SELECT 1 FROM dev_seed_versions WHERE version = 1) AS applied \gset
\if :applied
\else
SELECT EXISTS (SELECT 1 FROM visitor WHERE public_id = 'vis_8fJ2kQpL4nR7xW0a')
   AND EXISTS (SELECT 1 FROM film WHERE original_title = 'Inception')
   AND EXISTS (SELECT 1 FROM file WHERE external_url LIKE '%/0b76b2a2-d1c7-4f04-a284-80ff7bb709a4/600x900')
   AS legacy_applied \gset
INSERT INTO dev_seed_versions (version) VALUES (1);
\if :legacy_applied
\else
\ir seed_keys.sql
\ir track_seed.sql
SET LOCAL dev_seed.stage = '8';
\ir 000008_seed.up.sql
SET LOCAL dev_seed.stage = '11';
\ir 000011_seed_analytics.up.sql
SET LOCAL dev_seed.stage = '13';
\ir 000013_catalog_content.up.sql
SET LOCAL dev_seed.stage = '14';
\ir 000014_real_posters.up.sql

DO $$
DECLARE
    target record;
BEGIN
    FOR target IN SELECT name FROM seed_tracked_tables LOOP
        EXECUTE format('DROP TRIGGER a_dev_seed_insert ON %I.%I', current_schema(), target.name);
    END LOOP;
END;
$$;
\endif
\endif
COMMIT;
