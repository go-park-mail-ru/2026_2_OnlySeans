BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM object_deletion_queue) THEN RAISE EXCEPTION 'pending object deletions must be processed before downgrade'; END IF;
END $$;
DROP TRIGGER cleanup_deleted_object ON file;
DROP FUNCTION enqueue_deleted_object();
DROP TABLE object_deletion_queue;
ALTER TABLE file DROP COLUMN storage_bucket;
DELETE FROM calendar_schema_migrations WHERE version=23;
COMMIT;
