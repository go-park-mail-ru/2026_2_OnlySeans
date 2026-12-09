ALTER TABLE film
    ADD COLUMN tmdb_id bigint,
    ADD CONSTRAINT film_tmdb_id_check CHECK (tmdb_id > 0);

CREATE UNIQUE INDEX film_type_tmdb_id_uidx ON film (film_type, tmdb_id)
    WHERE tmdb_id IS NOT NULL;

CREATE TABLE tmdb_keyword (
    id bigint PRIMARY KEY CHECK (id > 0),
    name text NOT NULL CHECK (length(btrim(name)) > 0)
);

CREATE TABLE film_tmdb_keyword (
    film_id bigint NOT NULL REFERENCES film (id) ON DELETE CASCADE,
    keyword_id bigint NOT NULL REFERENCES tmdb_keyword (id) ON DELETE CASCADE,
    PRIMARY KEY (film_id, keyword_id)
);

CREATE INDEX film_tmdb_keyword_keyword_id_idx ON film_tmdb_keyword (keyword_id, film_id);
