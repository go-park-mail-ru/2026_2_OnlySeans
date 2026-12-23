SELECT pg_advisory_lock(2026020019);
CREATE TABLE IF NOT EXISTS calendar_schema_migrations (
    version integer PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

CREATE FUNCTION pg_temp.apply_calendar_migration(
    migration_version integer,
    migration_path text,
    schema_exists boolean DEFAULT false
) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    migration_sql text;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = migration_version) THEN
        RETURN;
    END IF;

    IF NOT schema_exists THEN
        SELECT source INTO STRICT migration_sql
        FROM pg_temp.calendar_migration_sources WHERE path = migration_path;

        migration_sql := regexp_replace(migration_sql, '^\s*BEGIN;\s*(.*)\s*COMMIT;\s*$', '\1');
        EXECUTE migration_sql;
    END IF;

    INSERT INTO calendar_schema_migrations(version) VALUES (migration_version);
END;
$$;

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 19) THEN
        RETURN;
    END IF;

    schema_exists := EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='film' AND column_name='russia_premiere_date');
    IF schema_exists THEN
        IF NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
            AND table_name='film' AND column_name='world_premiere_date')
        OR NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
            AND table_name='notification' AND column_name='notification_type')
        OR NOT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema()
            AND table_name='notification' AND column_name='film_id') THEN
            RAISE EXCEPTION 'incomplete calendar schema';
        END IF;
    END IF;

    PERFORM pg_temp.apply_calendar_migration(19, 'services/catalog/db/migrations/000019_release_calendar.up.sql', schema_exists);
END;
$$;

SELECT pg_temp.apply_calendar_migration(21, 'services/catalog/db/migrations/000021_preserve_release_history.up.sql');

SELECT pg_temp.apply_calendar_migration(
    22, 'db/migrations/000022_file_cleanup.up.sql',
    to_regclass(format('%I.file_cleanup_queue',current_schema())) IS NOT NULL
);

SELECT pg_temp.apply_calendar_migration(
    23, 'db/migrations/000023_object_deletion.up.sql',
    to_regclass(format('%I.object_deletion_queue',current_schema())) IS NOT NULL
    AND EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'file' AND column_name = 'storage_bucket'
    )
);

SELECT pg_temp.apply_calendar_migration(
    24, 'db/migrations/000024_storage_endpoint.up.sql',
    EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'file' AND column_name = 'storage_endpoint'
    )
);

SELECT pg_temp.apply_calendar_migration(25, 'services/user/db/migrations/000025_case_insensitive_account.up.sql');

SELECT pg_temp.apply_calendar_migration(26, 'services/catalog/db/migrations/000026_drop_film_release.compat.sql');

SELECT pg_temp.apply_calendar_migration(27, 'services/user/db/migrations/000027_required_roles.up.sql');

SELECT pg_temp.apply_calendar_migration(28, 'db/migrations/000028_film_open_event_type.up.sql');

SELECT pg_temp.apply_calendar_migration(29, 'db/migrations/000029_search.up.sql');

SELECT pg_temp.apply_calendar_migration(30, 'db/migrations/000030_premiere_interactions.up.sql');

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

SELECT pg_temp.apply_calendar_migration(
    31, 'services/catalog/db/migrations/000031_release_notifications.up.sql',
    to_regclass(format('%I.release_subscription_reminder',current_schema())) IS NOT NULL
);

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 32) THEN
        RETURN;
    END IF;

    schema_exists := EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='film'
        AND column_name='release_revision');
    IF schema_exists THEN
        IF NOT EXISTS (
            SELECT 1 FROM pg_trigger
            WHERE tgrelid=to_regclass(format('%I.film',current_schema()))
            AND tgname='film_release_revision' AND NOT tgisinternal
            AND tgfoid=to_regprocedure(format('%I.bump_film_release_revision()',current_schema()))
            AND tgenabled IN ('O','A')
        ) THEN
            RAISE EXCEPTION 'incomplete release revision schema';
        END IF;
    END IF;

    PERFORM pg_temp.apply_calendar_migration(32, 'services/catalog/db/migrations/000032_release_revision.up.sql', schema_exists);
END;
$$;

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 33) THEN
        RETURN;
    END IF;

    schema_exists := to_regclass(format('%I.release_reminder_processing',current_schema())) IS NOT NULL;
    IF schema_exists THEN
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
    END IF;

    PERFORM pg_temp.apply_calendar_migration(33, 'services/catalog/db/migrations/000033_release_reminder_processing.up.sql', schema_exists);
END;
$$;

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 34) THEN
        RETURN;
    END IF;

    schema_exists := EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='notification'
        AND column_name='release_revision');
    IF schema_exists THEN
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
    END IF;

    PERFORM pg_temp.apply_calendar_migration(34, 'services/catalog/db/migrations/000034_notification_reminder_identity.up.sql', schema_exists);
END;
$$;

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 35) THEN
        RETURN;
    END IF;

    schema_exists := EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='notification'
        AND column_name='superseded_at');
    IF schema_exists THEN
        IF to_regclass(format('%I.notification_release_identity_idx',current_schema())) IS NULL THEN
            RAISE EXCEPTION 'incomplete reminder delivery schema';
        END IF;
    END IF;

    PERFORM pg_temp.apply_calendar_migration(35, 'services/catalog/db/migrations/000035_reminder_delivery.up.sql', schema_exists);
END;
$$;

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 36) THEN
        RETURN;
    END IF;

    schema_exists := EXISTS (SELECT 1 FROM information_schema.columns
        WHERE table_schema=current_schema() AND table_name='notification'
        AND column_name='first_shown_at');
    IF schema_exists THEN
        IF NOT EXISTS (SELECT 1 FROM pg_constraint
            WHERE conrelid=to_regclass(format('%I.notification',current_schema()))
            AND conname='notification_display_lifetime_check' AND contype='c')
        OR (SELECT count(*) FROM information_schema.columns
            WHERE table_schema=current_schema() AND table_name='notification'
            AND column_name IN ('first_shown_at','expires_at','dismissed_at')) <> 3 THEN
            RAISE EXCEPTION 'incomplete notification lifecycle schema';
        END IF;
    END IF;

    PERFORM pg_temp.apply_calendar_migration(36, 'services/catalog/db/migrations/000036_notification_lifecycle.up.sql', schema_exists);
END;
$$;

DO $$
DECLARE
    schema_exists boolean;
BEGIN
    IF EXISTS (SELECT 1 FROM calendar_schema_migrations WHERE version = 37) THEN
        RETURN;
    END IF;

    schema_exists := to_regclass(format('%I.push_subscription',current_schema())) IS NOT NULL;
    IF schema_exists THEN
        IF to_regclass(format('%I.notification_push_outbox',current_schema())) IS NULL
        OR (SELECT count(*) FROM pg_constraint
            WHERE conrelid=to_regclass(format('%I.notification_push_outbox',current_schema()))
            AND contype='f' AND confdeltype='c') <> 2 THEN
            RAISE EXCEPTION 'incomplete push outbox schema';
        END IF;
    END IF;

    PERFORM pg_temp.apply_calendar_migration(37, 'services/catalog/db/migrations/000037_push_outbox.up.sql', schema_exists);
END;
$$;

SELECT pg_temp.apply_calendar_migration(
    38, 'services/catalog/db/migrations/000038_tmdb_keywords.up.sql',
    to_regclass(format('%I.tmdb_keyword', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.film_tmdb_keyword', current_schema())) IS NOT NULL
    AND EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'film' AND column_name = 'tmdb_id'
    )
);

SELECT pg_temp.apply_calendar_migration(
    39, 'services/catalog/db/migrations/000039_film_similar_ranking.up.sql',
    to_regclass(format('%I.film_similar_ranking', current_schema())) IS NOT NULL
);

DELETE FROM calendar_schema_migrations
WHERE version = 40
    AND to_regclass(format('%I.film_location', current_schema())) IS NULL
    AND to_regclass(format('%I.profile_review_page_idx', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.profile_rating_page_idx', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.profile_folder_page_idx', current_schema())) IS NOT NULL;

BEGIN;
SELECT pg_temp.apply_calendar_migration(40, 'services/catalog/db/migrations/000040_film_locations.up.sql');
SELECT pg_temp.apply_calendar_migration(41, 'services/catalog/db/migrations/000041_film_location_photos.up.sql');
SELECT pg_temp.apply_calendar_migration(42, 'services/catalog/db/migrations/000042_film_location_facets.up.sql');
COMMIT;

SELECT pg_temp.apply_calendar_migration(43, 'services/user/db/migrations/000043_profile_privacy.up.sql');
-- A restored database may already have discussions but no migration journal.
SELECT pg_temp.apply_calendar_migration(
    44, 'db/migrations/000044_discussions.up.sql',
    to_regclass(format('%I.discussion_photo', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.discussion_reaction', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.discussion_like', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.discussion_film_idx', current_schema())) IS NOT NULL
    AND to_regclass(format('%I.discussion_visible_idx', current_schema())) IS NOT NULL
    AND EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'film_discussion' AND column_name = 'topic'
    )
    AND EXISTS (
        SELECT 1 FROM information_schema.columns
        WHERE table_schema = current_schema() AND table_name = 'discussion_message' AND column_name = 'quote_id'
    )
    AND NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conrelid = to_regclass(format('%I.film_discussion', current_schema()))
          AND conname = 'film_discussion_film_id_key'
    )
);
SELECT pg_temp.apply_calendar_migration(
    45, 'services/catalog/db/migrations/000045_recommendation_keyword_exclusion.up.sql',
    to_regclass(format('%I.recommendation_keyword_exclusion', current_schema())) IS NOT NULL
);
SELECT pg_advisory_unlock(2026020019);
