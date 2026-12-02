CREATE OR REPLACE FUNCTION pg_temp.seed_key_columns(target regclass) RETURNS text[]
LANGUAGE sql STABLE AS $$
    SELECT array_agg(a.attname::text ORDER BY k.ordinality)
           || CASE WHEN count(*) > 1 AND EXISTS (
               SELECT 1 FROM pg_attribute
               WHERE attrelid = target AND attname = 'created_at' AND NOT attisdropped
           ) THEN ARRAY['created_at'] ELSE ARRAY[]::text[] END
    FROM pg_constraint p
    CROSS JOIN LATERAL unnest(p.conkey) WITH ORDINALITY AS k(attnum, ordinality)
    JOIN pg_attribute a ON a.attrelid = p.conrelid AND a.attnum = k.attnum
    WHERE p.contype = 'p' AND p.conrelid = target;
$$;

CREATE OR REPLACE FUNCTION pg_temp.seed_row_key(row_data jsonb, columns text[]) RETURNS jsonb
LANGUAGE sql IMMUTABLE AS $$
    SELECT jsonb_object_agg(column_name, row_data -> column_name)
    FROM unnest(columns) AS column_name;
$$;
