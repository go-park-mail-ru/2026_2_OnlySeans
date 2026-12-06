\set ON_ERROR_STOP on
SELECT pg_advisory_lock(2026020019);
CREATE TABLE IF NOT EXISTS calendar_schema_migrations (
    version integer PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=19) AS migrated \gset
\if :migrated
\else
SELECT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema=current_schema() AND table_name='film' AND column_name='russia_premiere_date') AS existing \gset
\if :existing
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
        AND table_name='film' AND column_name='world_premiere_date')
    OR NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
        AND table_name='notification' AND column_name='notification_type')
    OR NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
        AND table_name='notification' AND column_name='film_id') THEN
        RAISE EXCEPTION 'incomplete calendar schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000019_release_calendar.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES (19);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=21) AS migrated \gset
\if :migrated
\else
\ir ../services/catalog/db/migrations/000021_preserve_release_history.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES (21);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=22) AS migrated \gset
\if :migrated
\else
SELECT to_regclass(format('%I.file_cleanup_queue',current_schema())) IS NOT NULL AS existing \gset
\if :existing
\else
\ir migrations/000022_file_cleanup.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES (22);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=23) AS migrated \gset
\if :migrated
\else
SELECT to_regclass(format('%I.object_deletion_queue',current_schema())) IS NOT NULL
AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='file' AND column_name='storage_bucket') AS existing \gset
\if :existing
\else
\ir migrations/000023_object_deletion.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES (23);
\endif
SELECT EXISTS(SELECT 1 FROM calendar_schema_migrations WHERE version=24) AS migrated \gset
\if :migrated
\else
SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='file' AND column_name='storage_endpoint') AS existing \gset
\if :existing
\else
\ir migrations/000024_storage_endpoint.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(24);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=25) AS migrated \gset
\if :migrated
\else
\ir ../services/user/db/migrations/000025_case_insensitive_account.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(25);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=26) AS migrated \gset
\if :migrated
\else
\ir ../services/catalog/db/migrations/000026_drop_film_release.compat.sql
INSERT INTO calendar_schema_migrations(version) VALUES(26);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=27) AS migrated \gset
\if :migrated
\else
\ir ../services/user/db/migrations/000027_required_roles.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(27);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=28) AS migrated \gset
\if :migrated
\else
\ir migrations/000028_film_open_event_type.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(28);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=29) AS migrated \gset
\if :migrated
\else
\ir migrations/000029_search.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(29);
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=30) AS migrated \gset
\if :migrated
\else
BEGIN;
\ir migrations/000030_premiere_interactions.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(30);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=31) AS migrated \gset
\if :migrated
\else
BEGIN;
\ir ../services/catalog/db/migrations/000031_film_locations.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(31);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=32) AS migrated \gset
\if :migrated
\else
BEGIN;
\ir ../services/catalog/db/migrations/000032_film_location_photos.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(32);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=33) AS migrated \gset
\if :migrated
\else
BEGIN;
\ir ../services/catalog/db/migrations/000033_film_location_facets.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(33);
COMMIT;
\endif
SELECT pg_advisory_unlock(2026020019);
