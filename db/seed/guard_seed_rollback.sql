DO $$
BEGIN
    IF to_regclass(format('%I.dev_seed_rows', current_schema())) IS NULL THEN
        RAISE EXCEPTION 'The applied dev seed has no rollback journal';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM dev_seed_rows WHERE version = 1) THEN
        RAISE EXCEPTION 'The applied dev seed has no rollback journal';
    END IF;
END;
$$;

CREATE OR REPLACE FUNCTION pg_temp.guard_seed_change() RETURNS trigger
LANGUAGE plpgsql SET TimeZone = 'UTC' SET DateStyle = 'ISO, YMD' AS $$
DECLARE
    old_key jsonb := pg_temp.seed_row_key(to_jsonb(OLD), TG_ARGV[0]::text[]);
BEGIN
    IF TG_TABLE_SCHEMA <> current_schema() OR NOT EXISTS (
        SELECT 1 FROM dev_seed_rows
        WHERE version = 1 AND table_name = TG_TABLE_NAME AND row_key = old_key
    ) THEN
        RAISE EXCEPTION 'Dev seed rollback would change a row outside the seed in %', TG_RELID::regclass;
    END IF;

    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE FUNCTION pg_temp.skip_seed_object_deletion() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RETURN NULL;
END;
$$;

CREATE TEMP TABLE seed_guarded_tables (target regclass PRIMARY KEY) ON COMMIT DROP;
INSERT INTO seed_guarded_tables
WITH owned AS (
    SELECT DISTINCT format('%I.%I', current_schema(), table_name)::regclass AS target
    FROM dev_seed_rows WHERE version = 1
)
SELECT target FROM owned
UNION
SELECT c.conrelid
FROM pg_constraint AS c
JOIN owned ON owned.target = c.confrelid
WHERE c.contype = 'f' AND c.confdeltype IN ('c', 'n', 'd')
  AND c.conrelid <> 'file_cleanup_queue'::regclass;

DO $$
DECLARE
    guarded record;
    key_columns text[];
BEGIN
    FOR guarded IN SELECT target FROM seed_guarded_tables ORDER BY target::text LOOP
        key_columns := pg_temp.seed_key_columns(guarded.target);
        EXECUTE format(
            'CREATE TRIGGER a_dev_seed_guard BEFORE DELETE OR UPDATE ON %s FOR EACH ROW
             EXECUTE FUNCTION pg_temp.guard_seed_change(%L)',
            guarded.target, COALESCE(key_columns, ARRAY[]::text[])
        );
    END LOOP;
END;
$$;

-- The seed inserts file metadata without uploading objects.
CREATE TRIGGER a_dev_seed_skip_object_deletion BEFORE INSERT ON object_deletion_queue
FOR EACH ROW EXECUTE FUNCTION pg_temp.skip_seed_object_deletion();

CREATE OR REPLACE FUNCTION pg_temp.rollback_seed_stage(seed_stage integer) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE
    entry record;
    target regclass;
    key_match text;
BEGIN
    FOR entry IN
        SELECT table_name, row_key FROM dev_seed_rows
        WHERE version = 1 AND stage = seed_stage ORDER BY sequence_id DESC
    LOOP
        target := format('%I.%I', current_schema(), entry.table_name)::regclass;
        SELECT string_agg(format('row.%1$I = key.%1$I', column_name), ' AND ') INTO key_match
        FROM unnest(pg_temp.seed_key_columns(target)) AS column_name;
        EXECUTE format(
            'DELETE FROM %1$s AS row USING jsonb_populate_record(NULL::%1$s, $1) AS key
             WHERE %2$s', target, key_match
        ) USING entry.row_key;
    END LOOP;
END;
$$;
