ALTER TABLE film_discussion ADD CONSTRAINT film_discussion_film_id_key UNIQUE (film_id);
ALTER TABLE discussion_message DROP CONSTRAINT discussion_message_message_text_check,
    ADD CONSTRAINT discussion_message_message_text_check CHECK (length(message_text) BETWEEN 1 AND 4000),
    DROP COLUMN quote_id;
DROP TABLE discussion_reaction, discussion_like, discussion_photo;
DROP INDEX discussion_visible_idx, discussion_film_idx;
ALTER TABLE film_discussion DROP COLUMN topic;
