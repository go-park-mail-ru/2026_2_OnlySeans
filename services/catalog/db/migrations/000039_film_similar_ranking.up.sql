CREATE TABLE film_similar_ranking (
    film_id bigint NOT NULL REFERENCES film (id) ON DELETE CASCADE,
    similar_film_id bigint NOT NULL REFERENCES film (id) ON DELETE CASCADE,
    position smallint NOT NULL CHECK (position BETWEEN 1 AND 10),
    score numeric NOT NULL CHECK (score > 0 AND score <= 1),
    PRIMARY KEY (film_id, position),
    UNIQUE (film_id, similar_film_id),
    CHECK (film_id <> similar_film_id)
);

CREATE INDEX film_similar_ranking_similar_film_id_idx ON film_similar_ranking (similar_film_id);
