\set ON_ERROR_STOP on

BEGIN;
-- Serialize refreshes while regular SELECTs continue to see the committed ranking.
LOCK TABLE film_similar_ranking IN SHARE ROW EXCLUSIVE MODE;
DELETE FROM film_similar_ranking;

WITH keyword_counts AS (
    SELECT film_id, COUNT(*) AS keyword_count
    FROM film_tmdb_keyword
    GROUP BY film_id
),
keyword_overlap AS (
    SELECT a.film_id AS first_id, b.film_id AS second_id, COUNT(*) AS shared_count
    FROM film_tmdb_keyword AS a
    JOIN film_tmdb_keyword AS b ON b.keyword_id = a.keyword_id AND a.film_id < b.film_id
    GROUP BY a.film_id, b.film_id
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
candidate_pairs AS (
    SELECT first_id, second_id FROM keyword_overlap
    UNION
    SELECT first_id, second_id FROM director_matches
),
scores AS (
    SELECT pair.first_id, pair.second_id,
           COALESCE(0.7 * overlap.shared_count
               / (first_keywords.keyword_count + second_keywords.keyword_count - overlap.shared_count), 0)
           + CASE WHEN dm.first_id IS NOT NULL THEN 0.3 ELSE 0 END AS score
    FROM candidate_pairs AS pair
    JOIN film AS first_film ON first_film.id = pair.first_id
    JOIN film AS second_film ON second_film.id = pair.second_id AND second_film.film_type = first_film.film_type
    LEFT JOIN keyword_overlap AS overlap USING (first_id, second_id)
    LEFT JOIN director_matches AS dm USING (first_id, second_id)
    LEFT JOIN keyword_counts AS first_keywords ON first_keywords.film_id = pair.first_id
    LEFT JOIN keyword_counts AS second_keywords ON second_keywords.film_id = pair.second_id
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
