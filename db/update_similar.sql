\set ON_ERROR_STOP on

BEGIN;
-- Serialize refreshes while regular SELECTs continue to see the committed ranking.
LOCK TABLE film_similar_ranking IN SHARE ROW EXCLUSIVE MODE;
DELETE FROM film_similar_ranking;

WITH filtered_keywords AS (
    SELECT fk.film_id, fk.keyword_id
    FROM film_tmdb_keyword AS fk
    JOIN tmdb_keyword AS tk ON tk.id = fk.keyword_id
    WHERE NOT EXISTS (
        SELECT 1
        FROM recommendation_keyword_exclusion AS exclusion
        WHERE LOWER(BTRIM(tk.name)) = exclusion.keyword_name
    )
),
keyword_counts AS (
    SELECT film_id, COUNT(*) AS keyword_count
    FROM filtered_keywords
    GROUP BY film_id
),
keyword_overlap AS (
    SELECT a.film_id AS first_id, b.film_id AS second_id, COUNT(*) AS shared_count
    FROM filtered_keywords AS a
    JOIN filtered_keywords AS b ON b.keyword_id = a.keyword_id AND a.film_id < b.film_id
    GROUP BY a.film_id, b.film_id
),
candidate_pairs AS (
    SELECT overlap.first_id, overlap.second_id, overlap.shared_count
    FROM keyword_overlap AS overlap
    JOIN film AS first_film ON first_film.id = overlap.first_id
    JOIN film AS second_film ON second_film.id = overlap.second_id
                            AND second_film.film_type = first_film.film_type
),
genre_counts AS (
    SELECT film_id, COUNT(*) AS genre_count
    FROM film_genre
    GROUP BY film_id
),
genre_overlap AS (
    SELECT pair.first_id, pair.second_id, COUNT(*) AS shared_count
    FROM candidate_pairs AS pair
    JOIN film_genre AS a ON a.film_id = pair.first_id
    JOIN film_genre AS b ON b.film_id = pair.second_id AND b.genre_id = a.genre_id
    GROUP BY pair.first_id, pair.second_id
),
directors AS (
    SELECT DISTINCT fp.film_id, fp.person_id
    FROM film_person AS fp
    JOIN role_type AS rt ON rt.id = fp.role_type_id
    WHERE rt.code = 'director'
),
director_matches AS (
    SELECT DISTINCT a.film_id AS first_id, b.film_id AS second_id
    FROM directors AS a
    JOIN directors AS b ON b.person_id = a.person_id AND a.film_id < b.film_id
),
scores AS (
    SELECT pair.first_id, pair.second_id,
           (pair.shared_count::numeric
               / (first_keywords.keyword_count + second_keywords.keyword_count - pair.shared_count))
           * (0.4 + 0.6 * COALESCE(genres.shared_count::numeric
               / NULLIF(first_genres.genre_count + second_genres.genre_count - genres.shared_count, 0), 0))
           * (CASE WHEN dm.first_id IS NOT NULL THEN 1.3 ELSE 1 END) / 1.3 AS score
    FROM candidate_pairs AS pair
    JOIN keyword_counts AS first_keywords ON first_keywords.film_id = pair.first_id
    JOIN keyword_counts AS second_keywords ON second_keywords.film_id = pair.second_id
    LEFT JOIN genre_overlap AS genres USING (first_id, second_id)
    LEFT JOIN genre_counts AS first_genres ON first_genres.film_id = pair.first_id
    LEFT JOIN genre_counts AS second_genres ON second_genres.film_id = pair.second_id
    LEFT JOIN director_matches AS dm USING (first_id, second_id)
),
directed_scores AS (
    SELECT first_id AS film_id, second_id AS similar_film_id, score FROM scores
    UNION ALL
    SELECT second_id, first_id, score FROM scores
),
ranking AS (
    SELECT film_id, similar_film_id, score,
           ROW_NUMBER() OVER (PARTITION BY film_id ORDER BY score DESC, similar_film_id) AS position
    FROM directed_scores
)
INSERT INTO film_similar_ranking (film_id, similar_film_id, position, score)
SELECT film_id, similar_film_id, position, score
FROM ranking
WHERE position <= 10;

COMMIT;
