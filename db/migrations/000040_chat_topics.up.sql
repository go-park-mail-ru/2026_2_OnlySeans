ALTER TABLE film_discussion
    ADD COLUMN topic_id uuid NOT NULL DEFAULT gen_random_uuid(),
    ADD COLUMN title text,
    ALTER COLUMN film_id DROP NOT NULL,
    DROP CONSTRAINT film_discussion_film_id_key,
    ADD CONSTRAINT film_discussion_topic_id_key UNIQUE (topic_id);

UPDATE film_discussion AS discussion
SET title = COALESCE(NULLIF(btrim(film.title), ''), 'Обсуждение фильма')
FROM film
WHERE film.id = discussion.film_id;

ALTER TABLE film_discussion
    ALTER COLUMN title SET NOT NULL,
    ADD CONSTRAINT film_discussion_title_check CHECK (length(btrim(title)) > 0);

CREATE INDEX film_discussion_film_id_idx
    ON film_discussion (film_id) WHERE film_id IS NOT NULL;

ALTER TABLE discussion_message
    ADD COLUMN reply_to_message_id bigint,
    ADD CONSTRAINT discussion_message_discussion_id_id_key UNIQUE (discussion_id, id),
    ADD CONSTRAINT discussion_message_reply_fkey FOREIGN KEY (discussion_id, reply_to_message_id)
        REFERENCES discussion_message (discussion_id, id),
    ADD CONSTRAINT discussion_message_no_self_reply_check CHECK (reply_to_message_id <> id);

CREATE TABLE discussion_reaction (
    message_id bigint NOT NULL REFERENCES discussion_message (id) ON DELETE CASCADE,
    account_id bigint NOT NULL REFERENCES account (id) ON DELETE CASCADE,
    emoji      text   NOT NULL CHECK (length(btrim(emoji)) > 0),
    PRIMARY KEY (message_id, account_id, emoji)
);

COMMENT ON TABLE film_discussion IS 'Тема чата с необязательной привязкой к фильму.';
