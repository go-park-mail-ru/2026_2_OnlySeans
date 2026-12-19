ALTER TABLE film_discussion
    ADD COLUMN creator_id bigint,
    ADD CONSTRAINT film_discussion_creator_id_fkey
        FOREIGN KEY (creator_id) REFERENCES account (id) ON DELETE SET NULL;

CREATE INDEX film_discussion_created_at_id_idx
    ON film_discussion (created_at DESC, id DESC);

CREATE INDEX film_discussion_film_created_at_id_idx
    ON film_discussion (film_id, created_at DESC, id DESC) WHERE film_id IS NOT NULL;

DROP INDEX film_discussion_film_id_idx;
