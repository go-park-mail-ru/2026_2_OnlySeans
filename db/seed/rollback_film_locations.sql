\set ON_ERROR_STOP on
BEGIN;
SELECT pg_advisory_xact_lock(2026020008);
SELECT to_regclass('dev_mock_film_locations') IS NOT NULL AS installed \gset
\if :installed
DELETE FROM film_location WHERE id IN (SELECT location_id FROM dev_mock_film_locations);
DROP TABLE dev_mock_film_locations;
\endif
COMMIT;
