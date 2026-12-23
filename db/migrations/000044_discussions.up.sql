ALTER TABLE film_discussion
    DROP CONSTRAINT film_discussion_film_id_key,
    ADD COLUMN topic text NOT NULL DEFAULT 'Общее обсуждение'
        CHECK (length(btrim(topic)) BETWEEN 1 AND 120);
CREATE INDEX discussion_film_idx ON film_discussion(film_id, id);
COMMENT ON TABLE film_discussion IS 'Тема обсуждения фильма';

ALTER TABLE discussion_message
    ADD COLUMN quote_id bigint REFERENCES discussion_message(id) ON DELETE SET NULL,
    DROP CONSTRAINT discussion_message_message_text_check,
    ADD CONSTRAINT discussion_message_message_text_check CHECK (length(message_text) <= 4000);
CREATE INDEX discussion_visible_idx ON discussion_message(discussion_id, id) WHERE deleted_at IS NULL;
COMMENT ON TABLE discussion_message IS 'Сообщение в теме обсуждения фильма';

CREATE TABLE discussion_photo (
    message_id bigint REFERENCES discussion_message ON DELETE CASCADE,
    position smallint CHECK (position BETWEEN 0 AND 9),
    content bytea NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 3145728),
    PRIMARY KEY (message_id, position)
);
CREATE TABLE discussion_reaction (
    message_id bigint REFERENCES discussion_message ON DELETE CASCADE,
    account_id bigint REFERENCES account ON DELETE CASCADE,
    emoji text CHECK (length(emoji) BETWEEN 1 AND 8),
    PRIMARY KEY (message_id, account_id, emoji)
);
CREATE TABLE discussion_like (
    discussion_id bigint REFERENCES film_discussion ON DELETE CASCADE,
    account_id bigint REFERENCES account ON DELETE CASCADE,
    PRIMARY KEY (discussion_id, account_id)
);
