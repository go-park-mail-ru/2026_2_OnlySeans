\set ON_ERROR_STOP on
SELECT pg_temp.rollback_seed_stage(14);

UPDATE film_file AS poster
SET sort_order = saved.old_order
FROM dev_seed_poster_order AS saved
WHERE saved.version = 1 AND saved.stage = 14
  AND (poster.film_id, poster.file_id, poster.created_at, poster.sort_order)
      = (saved.film_id, saved.file_id, saved.created_at, saved.shifted_order);
