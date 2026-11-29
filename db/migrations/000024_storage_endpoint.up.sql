BEGIN;
ALTER TABLE file ADD COLUMN storage_endpoint text;
ALTER TABLE object_deletion_queue ADD COLUMN storage_endpoint text;
CREATE OR REPLACE FUNCTION enqueue_deleted_object() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.storage_key IS NOT NULL THEN
  INSERT INTO object_deletion_queue(bucket,storage_key,storage_endpoint) VALUES(OLD.storage_bucket,OLD.storage_key,OLD.storage_endpoint);
 END IF;
 RETURN NULL;
END;
$$;
COMMIT;
