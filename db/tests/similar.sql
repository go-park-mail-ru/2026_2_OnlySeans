\set ON_ERROR_STOP on

-- Shadow every input and output in this psql session to use only fixture data.
CREATE TEMP TABLE film AS SELECT id, film_type FROM public.film WITH NO DATA;
CREATE TEMP TABLE film_genre AS SELECT film_id, genre_id FROM public.film_genre WITH NO DATA;
CREATE TEMP TABLE role_type AS SELECT id, code FROM public.role_type WITH NO DATA;
CREATE TEMP TABLE film_person AS SELECT film_id, person_id, role_type_id FROM public.film_person WITH NO DATA;
CREATE TEMP TABLE tmdb_keyword (LIKE public.tmdb_keyword INCLUDING ALL);
CREATE TEMP TABLE film_tmdb_keyword (LIKE public.film_tmdb_keyword INCLUDING ALL);
CREATE TEMP TABLE recommendation_keyword_exclusion (LIKE public.recommendation_keyword_exclusion INCLUDING ALL);
CREATE TEMP TABLE film_similar_ranking (LIKE public.film_similar_ranking INCLUDING ALL);
INSERT INTO recommendation_keyword_exclusion SELECT * FROM public.recommendation_keyword_exclusion;

INSERT INTO film VALUES
    (1, 'movie'), (2, 'movie'), (3, 'movie'), (4, 'movie'), (5, 'movie'),
    (6, 'movie'), (7, 'movie'), (8, 'series'), (9, 'movie'), (10, 'movie'), (11, 'movie');
INSERT INTO film SELECT id, 'movie' FROM GENERATE_SERIES(100, 111) AS id;

INSERT INTO tmdb_keyword VALUES
    (1, 'heist'), (2, 'friendship'), (3, 'undercover'), (4, '  WOMAN DIRECTOR  '),
    (5, 'Sequel'), (6, 'space'), (7, 'director'), (8, 'desert'), (9, 'chase');
INSERT INTO film_tmdb_keyword VALUES
    (1, 1), (1, 2), (1, 4), (2, 1), (2, 3), (2, 4), (2, 5), (3, 1), (4, 6),
    (5, 4), (6, 1), (8, 1), (9, 7), (10, 7), (11, 1), (11, 8);
INSERT INTO film_tmdb_keyword SELECT id, 9 FROM GENERATE_SERIES(100, 111) AS id;

INSERT INTO film_genre VALUES
    (1, 1), (1, 2), (2, 2), (2, 3), (3, 1), (3, 2), (4, 1), (7, 1), (8, 1), (9, 5), (10, 5), (11, 4);
INSERT INTO role_type VALUES (1, 'director'), (2, 'actor');
INSERT INTO film_person VALUES
    (1, 1, 1), (1, 1, 1), (1, 2, 1), (1, 3, 2), (2, 1, 1), (2, 2, 1),
    (3, 3, 1), (4, 1, 1), (5, 1, 1), (7, 1, 1), (8, 1, 1), (9, 5, 1), (10, 5, 1), (11, 4, 1);

\ir ../update_similar.sql

DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM (VALUES (1, 2, 0.2::numeric), (2, 1, 0.2), (1, 3, 5::numeric/13),
                     (1, 6, 2::numeric/13), (1, 11, 4::numeric/39), (9, 10, 1))
             AS expected(film_id, similar_film_id, score)
        LEFT JOIN film_similar_ranking AS actual USING (film_id, similar_film_id)
        WHERE actual.score IS NULL OR ABS(actual.score - expected.score) > 0.000000000001
    ) THEN
        RAISE EXCEPTION 'Incorrect Jaccard score, exclusion or director bonus';
    END IF;

    IF EXISTS (SELECT 1 FROM film_similar_ranking WHERE film_id IN (4, 5, 7, 8)) THEN
        RAISE EXCEPTION 'A director, an excluded keyword, a genre or a different film type created a recommendation';
    END IF;

    IF (SELECT ARRAY_AGG(similar_film_id ORDER BY position) FROM film_similar_ranking WHERE film_id = 100)
           IS DISTINCT FROM ARRAY(SELECT GENERATE_SERIES(101::bigint, 110::bigint))
       OR NOT EXISTS (SELECT 1 FROM film_similar_ranking WHERE film_id = 111 AND similar_film_id = 100) THEN
        RAISE EXCEPTION 'Incorrect tie-breaking, limit or direction of the top 10';
    END IF;

    IF (SELECT COUNT(*) FROM film_tmdb_keyword) <> 28 THEN
        RAISE EXCEPTION 'The refresh modified source keywords';
    END IF;
END $$;

CREATE TEMP TABLE first_similar_ranking AS TABLE film_similar_ranking;
\ir ../update_similar.sql

DO $$
BEGIN
    IF EXISTS (TABLE first_similar_ranking EXCEPT TABLE film_similar_ranking)
       OR EXISTS (TABLE film_similar_ranking EXCEPT TABLE first_similar_ranking) THEN
        RAISE EXCEPTION 'Repeated refresh changed the ranking';
    END IF;
END $$;
