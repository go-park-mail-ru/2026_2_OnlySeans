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

-- The similar-films branch originally used versions 31 and 32 before dev used them for releases.
BEGIN;
UPDATE calendar_schema_migrations SET version=38
WHERE version=31
  AND to_regclass(format('%I.film_tmdb_keyword', current_schema())) IS NOT NULL
  AND to_regclass(format('%I.release_subscription_reminder', current_schema())) IS NULL;
UPDATE calendar_schema_migrations SET version=39
WHERE version=32
  AND to_regclass(format('%I.film_similar_ranking', current_schema())) IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
      AND table_name='film' AND column_name='release_revision');
COMMIT;

SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=31) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.release_subscription_reminder',current_schema())) IS NOT NULL AS existing \gset
\if :existing
\else
\ir ../services/catalog/db/migrations/000031_release_notifications.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(31);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=32) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema=current_schema() AND table_name='film'
    AND column_name='release_revision') AS existing \gset
\if :existing
DO $$ BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_trigger
        WHERE tgrelid=to_regclass(format('%I.film',current_schema()))
        AND tgname='film_release_revision' AND NOT tgisinternal
        AND tgfoid=to_regprocedure(format('%I.bump_film_release_revision()',current_schema()))
        AND tgenabled IN ('O','A')
    ) THEN
        RAISE EXCEPTION 'incomplete release revision schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000032_release_revision.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(32);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=33) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.release_reminder_processing',current_schema())) IS NOT NULL AS existing \gset
\if :existing
DO $$ BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid=to_regclass(format('%I.release_reminder_processing',current_schema()))
        AND conname='release_reminder_processing_account_fkey'
        AND confrelid=to_regclass(format('%I.account',current_schema()))
        AND contype='f' AND confdeltype='c'
    ) OR NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid=to_regclass(format('%I.release_reminder_processing',current_schema()))
        AND conname='release_reminder_processing_film_fkey'
        AND confrelid=to_regclass(format('%I.film',current_schema()))
        AND contype='f' AND confdeltype='c'
    ) THEN
        RAISE EXCEPTION 'incomplete release reminder processing schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000033_release_reminder_processing.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(33);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=34) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema=current_schema() AND table_name='notification'
    AND column_name='release_revision') AS existing \gset
\if :existing
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='notification'
        AND column_name='remind_before_days')
    OR (SELECT count(*) FROM pg_constraint
        WHERE conrelid=to_regclass(format('%I.notification',current_schema()))
        AND contype='c' AND conname IN (
            'notification_release_revision_check',
            'notification_reminder_days_check',
            'notification_reminder_identity_check'
        )) <> 3 THEN
        RAISE EXCEPTION 'incomplete notification reminder identity schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000034_notification_reminder_identity.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(34);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=35) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema=current_schema() AND table_name='notification'
    AND column_name='superseded_at') AS existing \gset
\if :existing
DO $$ BEGIN
    IF to_regclass(format('%I.notification_release_identity_idx',current_schema())) IS NULL THEN
        RAISE EXCEPTION 'incomplete reminder delivery schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000035_reminder_delivery.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(35);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=36) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT EXISTS (SELECT 1 FROM information_schema.columns
    WHERE table_schema=current_schema() AND table_name='notification'
    AND column_name='first_shown_at') AS existing \gset
\if :existing
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint
        WHERE conrelid=to_regclass(format('%I.notification',current_schema()))
        AND conname='notification_display_lifetime_check' AND contype='c')
    OR (SELECT count(*) FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='notification'
        AND column_name IN ('first_shown_at','expires_at','dismissed_at')) <> 3 THEN
        RAISE EXCEPTION 'incomplete notification lifecycle schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000036_notification_lifecycle.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(36);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=37) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.push_subscription',current_schema())) IS NOT NULL AS existing \gset
\if :existing
DO $$ BEGIN
    IF to_regclass(format('%I.notification_push_outbox',current_schema())) IS NULL
    OR (SELECT count(*) FROM pg_constraint
        WHERE conrelid=to_regclass(format('%I.notification_push_outbox',current_schema()))
        AND contype='f' AND confdeltype='c') <> 2 THEN
        RAISE EXCEPTION 'incomplete push outbox schema';
    END IF;
END $$;
\else
\ir ../services/catalog/db/migrations/000037_push_outbox.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(37);
COMMIT;
\endif

SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=38) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.tmdb_keyword', current_schema())) IS NOT NULL
   AND to_regclass(format('%I.film_tmdb_keyword', current_schema())) IS NOT NULL
   AND EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
       AND table_name='film' AND column_name='tmdb_id') AS existing \gset
\if :existing
\else
\ir ../services/catalog/db/migrations/000038_tmdb_keywords.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(38);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=39) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.film_similar_ranking', current_schema())) IS NOT NULL AS existing \gset
\if :existing
\else
\ir ../services/catalog/db/migrations/000039_film_similar_ranking.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(39);
COMMIT;
\endif

SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=40) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.film_location', current_schema())) IS NOT NULL AS existing \gset
\if :existing
\else
\ir ../services/catalog/db/migrations/000040_film_locations.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(40);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=41) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT to_regclass(format('%I.film_location_photo', current_schema())) IS NOT NULL AS existing \gset
\if :existing
\else
\ir ../services/catalog/db/migrations/000041_film_location_photos.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(41);
COMMIT;
\endif
SELECT EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version=42) AS migrated \gset
\if :migrated
\else
BEGIN;
SELECT count(*) = 3 AS existing
FROM information_schema.columns
WHERE table_schema=current_schema() AND table_name='film_location'
  AND column_name IN ('category', 'visitable', 'country') \gset
\if :existing
\else
\ir ../services/catalog/db/migrations/000042_film_location_facets.up.sql
\endif
INSERT INTO calendar_schema_migrations(version) VALUES(42);
COMMIT;
\endif
SELECT pg_advisory_unlock(2026020019);
