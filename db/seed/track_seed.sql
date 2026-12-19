CREATE TABLE IF NOT EXISTS dev_seed_rows (
    sequence_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    version integer NOT NULL REFERENCES dev_seed_versions (version),
    stage integer NOT NULL CHECK (stage IN (8, 11, 13, 14)),
    table_name text NOT NULL,
    row_key jsonb NOT NULL,
    UNIQUE (version, table_name, row_key)
);

CREATE TABLE IF NOT EXISTS dev_seed_poster_order (
    version integer NOT NULL REFERENCES dev_seed_versions (version),
    stage integer NOT NULL CHECK (stage IN (13, 14)),
    film_id bigint NOT NULL,
    file_id bigint NOT NULL,
    created_at timestamptz NOT NULL,
    old_order smallint NOT NULL,
    shifted_order smallint NOT NULL,
    PRIMARY KEY (version, stage, film_id, file_id)
);

CREATE TEMP TABLE demo_films (
    id bigint PRIMARY KEY,
    title text NOT NULL UNIQUE
) ON COMMIT DROP;

CREATE TEMP TABLE seed_tracked_tables (name text PRIMARY KEY) ON COMMIT DROP;
INSERT INTO seed_tracked_tables (name) VALUES
    ('account'), ('account_ban'), ('account_role_history'), ('analytic_event'),
    ('collection'), ('collection_film'), ('country'), ('discussion_message'), ('discussion_reaction'),
    ('episode'), ('event_type'), ('file'), ('film'), ('film_country'),
    ('film_discussion'), ('film_file'), ('film_genre'), ('film_person'),
    ('film_rating'), ('film_rating_daily'), ('film_rating_history'), ('folder'),
    ('folder_item'), ('genre'), ('moderation_task'), ('notification'), ('page'),
    ('person'), ('release_subscription'), ('review'), ('role_type'),
    ('search_query'), ('season'), ('similar_film'), ('traffic_source'), ('visit'),
    ('visitor');

CREATE OR REPLACE FUNCTION pg_temp.track_seed_insert() RETURNS trigger
LANGUAGE plpgsql SET TimeZone = 'UTC' SET DateStyle = 'ISO, YMD' AS $$
BEGIN
    INSERT INTO dev_seed_rows (version, stage, table_name, row_key)
    VALUES (1, current_setting('dev_seed.stage')::integer, TG_TABLE_NAME,
            pg_temp.seed_row_key(to_jsonb(NEW), TG_ARGV[0]::text[]));
    RETURN NULL;
END;
$$;

DO $$
DECLARE
    target record;
    key_columns text[];
BEGIN
    FOR target IN SELECT name FROM seed_tracked_tables ORDER BY name LOOP
        key_columns := pg_temp.seed_key_columns(format('%I.%I', current_schema(), target.name)::regclass);
        -- Record parents before existing AFTER INSERT triggers add history rows.
        EXECUTE format(
            'CREATE TRIGGER a_dev_seed_insert AFTER INSERT ON %I.%I FOR EACH ROW
             EXECUTE FUNCTION pg_temp.track_seed_insert(%L)',
            current_schema(), target.name, key_columns
        );
    END LOOP;
END;
$$;
