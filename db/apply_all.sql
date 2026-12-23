\set ON_ERROR_STOP on
\ir ../services/user/db/migrations/000001_account.up.sql
\ir ../services/user/db/migrations/000002_file.up.sql
\ir ../services/catalog/db/migrations/000003_catalog.up.sql
\ir ../services/persons/db/migrations/000004_person.up.sql
\ir migrations/000005_rating_review.up.sql
\ir ../services/catalog/db/migrations/000006_library.up.sql
\ir migrations/000007_moderation_chat.up.sql
\ir migrations/000009_history.up.sql
\ir migrations/000010_analytics.up.sql
\ir ../services/user/db/migrations/000012_account_username.up.sql
\ir migrations/000015_review_version.up.sql
\ir ../services/persons/db/migrations/000017_person_catalog_details.up.sql
\ir ../services/catalog/db/migrations/000018_account_preferences.up.sql
\ir ../services/catalog/db/migrations/000019_release_calendar.up.sql
\ir ../services/catalog/db/migrations/000021_preserve_release_history.up.sql
\ir migrations/000022_file_cleanup.up.sql
\ir migrations/000023_object_deletion.up.sql
\ir migrations/000024_storage_endpoint.up.sql
\ir ../services/user/db/migrations/000025_case_insensitive_account.up.sql
\ir ../services/catalog/db/migrations/000026_drop_film_release.up.sql
\ir ../services/user/db/migrations/000027_required_roles.up.sql
\ir migrations/000028_film_open_event_type.up.sql
\ir migrations/000029_search.up.sql
\ir migrations/000030_premiere_interactions.up.sql
\ir ../services/catalog/db/migrations/000031_release_notifications.up.sql
\ir ../services/catalog/db/migrations/000032_release_revision.up.sql
\ir ../services/catalog/db/migrations/000033_release_reminder_processing.up.sql
\ir ../services/catalog/db/migrations/000034_notification_reminder_identity.up.sql
\ir ../services/catalog/db/migrations/000035_reminder_delivery.up.sql
\ir ../services/catalog/db/migrations/000036_notification_lifecycle.up.sql
\ir ../services/catalog/db/migrations/000037_push_outbox.up.sql
\ir ../services/catalog/db/migrations/000038_tmdb_keywords.up.sql
\ir ../services/catalog/db/migrations/000039_film_similar_ranking.up.sql
\ir ../services/catalog/db/migrations/000040_film_locations.up.sql
\ir ../services/catalog/db/migrations/000041_film_location_photos.up.sql
\ir ../services/catalog/db/migrations/000042_film_location_facets.up.sql
\ir register_schema.sql
\ir ../services/user/db/migrations/000043_profile_privacy.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(43);
\ir migrations/000044_discussions.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(44);
\ir ../services/catalog/db/migrations/000045_recommendation_keyword_exclusion.up.sql
INSERT INTO calendar_schema_migrations(version) VALUES(45);
