CREATE INDEX film_discussion_film_id_idx
    ON film_discussion (film_id) WHERE film_id IS NOT NULL;

DROP INDEX film_discussion_film_created_at_id_idx;
DROP INDEX film_discussion_created_at_id_idx;

ALTER TABLE film_discussion DROP COLUMN creator_id;
