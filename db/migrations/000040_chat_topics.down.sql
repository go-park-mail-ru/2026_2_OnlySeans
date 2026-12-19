-- Restore the original film constraints before removing chat data.
ALTER TABLE film_discussion
    ALTER COLUMN film_id SET NOT NULL,
    ADD CONSTRAINT film_discussion_film_id_key UNIQUE (film_id);

DROP TABLE discussion_reaction;

ALTER TABLE discussion_message
    DROP CONSTRAINT discussion_message_reply_fkey,
    DROP CONSTRAINT discussion_message_no_self_reply_check,
    DROP CONSTRAINT discussion_message_discussion_id_id_key,
    DROP COLUMN reply_to_message_id;

DROP INDEX film_discussion_film_id_idx;

ALTER TABLE film_discussion
    DROP COLUMN topic_id,
    DROP COLUMN title;

COMMENT ON TABLE film_discussion IS 'Комната обсуждения фильма, одна на фильм.';
