BEGIN;
ALTER TABLE file ADD COLUMN storage_bucket text;
CREATE TABLE object_deletion_queue (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 bucket text,
 storage_key text NOT NULL,
 queued_at timestamptz NOT NULL DEFAULT now(),
 next_attempt_at timestamptz NOT NULL DEFAULT now(),
 attempts integer NOT NULL DEFAULT 0
);
CREATE OR REPLACE FUNCTION enqueue_detached_file() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE old_id bigint;
BEGIN
 old_id := (to_jsonb(OLD)->>TG_ARGV[0])::bigint;
 IF old_id IS NOT NULL AND (TG_OP='DELETE' OR old_id IS DISTINCT FROM (to_jsonb(NEW)->>TG_ARGV[0])::bigint) THEN
  INSERT INTO file_cleanup_queue(file_id) SELECT id FROM file WHERE id=old_id ON CONFLICT DO NOTHING;
 END IF;
 RETURN NULL;
END;
$$;
CREATE FUNCTION enqueue_deleted_object() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF OLD.storage_key IS NOT NULL THEN
  INSERT INTO object_deletion_queue(bucket,storage_key) VALUES(OLD.storage_bucket,OLD.storage_key);
 END IF;
 RETURN NULL;
END;
$$;
CREATE TRIGGER cleanup_deleted_object AFTER DELETE ON file FOR EACH ROW EXECUTE FUNCTION enqueue_deleted_object();
COMMIT;
