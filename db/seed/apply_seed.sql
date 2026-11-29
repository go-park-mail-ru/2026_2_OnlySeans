\set ON_ERROR_STOP on
BEGIN;
SELECT pg_advisory_xact_lock(2026020008);
CREATE TABLE IF NOT EXISTS dev_seed_versions (version integer PRIMARY KEY);
SELECT EXISTS (SELECT 1 FROM dev_seed_versions WHERE version=1) AS applied \gset
\if :applied
\else
SELECT EXISTS (SELECT 1 FROM account WHERE email='anna@example.com')
   AND EXISTS (SELECT 1 FROM visitor WHERE public_id='vis_8fJ2kQpL4nR7xW0a')
   AND EXISTS (SELECT 1 FROM film WHERE original_title='Inception')
   AND EXISTS (SELECT 1 FROM file WHERE external_url LIKE '%/0b76b2a2-d1c7-4f04-a284-80ff7bb709a4/600x900')
   AS legacy_applied \gset
\if :legacy_applied
\else
\ir 000008_seed.up.sql
\ir 000011_seed_analytics.up.sql
\ir 000013_catalog_content.up.sql
\ir 000014_real_posters.up.sql
\endif
INSERT INTO dev_seed_versions(version) VALUES (1);
\endif
COMMIT;
