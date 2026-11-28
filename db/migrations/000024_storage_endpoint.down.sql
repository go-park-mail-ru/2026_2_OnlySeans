BEGIN;
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM object_deletion_queue) THEN RAISE EXCEPTION 'pending deletions must be processed before downgrade'; END IF;
END $$;
CREATE OR REPLACE FUNCTION enqueue_deleted_object() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.storage_key IS NOT NULL THEN
  INSERT INTO object_deletion_queue(bucket,storage_key) VALUES(OLD.storage_bucket,OLD.storage_key);
 END IF;
 RETURN NULL;
END;
$$;
ALTER TABLE file DROP COLUMN storage_endpoint;
ALTER TABLE object_deletion_queue DROP COLUMN storage_endpoint;
DO $$ BEGIN
 IF to_regclass(format('%I.calendar_schema_migrations',current_schema())) IS NOT NULL THEN DELETE FROM calendar_schema_migrations WHERE version=24; END IF;
END $$;
COMMIT;
