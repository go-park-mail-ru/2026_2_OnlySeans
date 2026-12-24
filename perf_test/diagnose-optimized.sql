\set ON_ERROR_STOP on
\timing on
SELECT current_database(), version();
SELECT relname, n_live_tup, n_dead_tup, last_analyze, last_autoanalyze
FROM pg_stat_user_tables WHERE relname IN ('film','film_genre','film_file','file');
SELECT tablename,indexname,indexdef FROM pg_indexes
WHERE schemaname='public' AND tablename IN ('film','film_genre','film_file','file')
ORDER BY tablename,indexname;

EXPLAIN (ANALYZE, BUFFERS, SETTINGS)
SELECT count(*) FROM film;

EXPLAIN (ANALYZE, BUFFERS, SETTINGS)
WITH page AS MATERIALIZED (
    SELECT id FROM film ORDER BY id LIMIT :page_limit OFFSET :page_offset
)
SELECT f.id, f.title, f.original_title, f.film_type, f.production_year,
       f.duration_min, f.age_limit, f.description,
       (SELECT fl.external_url FROM film_file AS ff JOIN file AS fl ON fl.id=ff.file_id
        WHERE ff.film_id=f.id AND ff.file_role='poster' ORDER BY ff.sort_order LIMIT 1),
       (SELECT COALESCE(fl.external_url, '/static/' || fl.storage_key)
        FROM film_file AS ff JOIN file AS fl ON fl.id=ff.file_id
        WHERE ff.film_id=f.id AND ff.file_role='trailer' ORDER BY ff.sort_order LIMIT 1),
       (SELECT CASE WHEN fl.external_url IS NULL THEN fl.storage_key END
        FROM film_file AS ff JOIN file AS fl ON fl.id=ff.file_id
        WHERE ff.film_id=f.id AND ff.file_role='poster' ORDER BY ff.sort_order LIMIT 1)
FROM page JOIN film AS f ON f.id = page.id ORDER BY f.id;

EXPLAIN (ANALYZE, BUFFERS, SETTINGS)
SELECT fg.film_id, g.id, g.name, g.slug
FROM film_genre AS fg JOIN genre AS g ON g.id=fg.genre_id
WHERE fg.film_id = ANY(ARRAY(SELECT id FROM film ORDER BY id LIMIT :page_limit OFFSET :page_offset))
ORDER BY fg.film_id, g.id;
