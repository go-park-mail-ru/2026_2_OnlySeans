-- Compare both formulas independently of the stored ranking.
WITH target_titles(title) AS (
    VALUES ('Джентльмены'), ('Интерстеллар'), ('Тёмный рыцарь: Возрождение легенды'),
           ('Аниара: Космическая обитель'), ('Ледяной урожай'), ('Артист'),
           ('Донни Дарко'), ('Кунг-фу Панда 2')
),
keyword_sets AS (
    SELECT fk.film_id,
           ARRAY_AGG(fk.keyword_id) AS all_keywords,
           ARRAY_AGG(fk.keyword_id) FILTER (WHERE exclusion.keyword_name IS NULL) AS thematic_keywords
    FROM film_tmdb_keyword AS fk
    JOIN tmdb_keyword AS tk ON tk.id = fk.keyword_id
    LEFT JOIN recommendation_keyword_exclusion AS exclusion
        ON LOWER(BTRIM(tk.name)) = exclusion.keyword_name
    GROUP BY fk.film_id
),
genre_sets AS (
    SELECT film_id, ARRAY_AGG(genre_id) AS genres
    FROM film_genre
    GROUP BY film_id
),
director_sets AS (
    SELECT fp.film_id, ARRAY_AGG(DISTINCT fp.person_id) AS directors
    FROM film_person AS fp
    JOIN role_type AS rt ON rt.id = fp.role_type_id
    WHERE rt.code = 'director'
    GROUP BY fp.film_id
),
film_features AS (
    SELECT f.id, f.title, f.film_type, k.all_keywords, k.thematic_keywords, g.genres, d.directors
    FROM film AS f
    LEFT JOIN keyword_sets AS k ON k.film_id = f.id
    LEFT JOIN genre_sets AS g ON g.film_id = f.id
    LEFT JOIN director_sets AS d ON d.film_id = f.id
),
pair_scores AS (
    SELECT a.id AS film_id, b.id AS similar_film_id,
           COALESCE(0.7 * overlap.all_keywords
               / NULLIF(CARDINALITY(a.all_keywords) + CARDINALITY(b.all_keywords) - overlap.all_keywords, 0), 0)
               + CASE WHEN a.directors && b.directors THEN 0.3 ELSE 0 END AS old_score,
           COALESCE(overlap.thematic_keywords::numeric
               / NULLIF(CARDINALITY(a.thematic_keywords) + CARDINALITY(b.thematic_keywords) - overlap.thematic_keywords, 0), 0)
               * (0.4 + 0.6 * COALESCE(overlap.genres::numeric
               / NULLIF(CARDINALITY(a.genres) + CARDINALITY(b.genres) - overlap.genres, 0), 0))
               * (CASE WHEN a.directors && b.directors THEN 1.3 ELSE 1 END) / 1.3 AS new_score
    FROM target_titles AS target
    JOIN film_features AS a ON a.title = target.title
    JOIN film_features AS b ON b.film_type = a.film_type AND b.id <> a.id
    CROSS JOIN LATERAL (
        SELECT (SELECT COUNT(*) FROM UNNEST(a.all_keywords) AS k(id) WHERE k.id = ANY(b.all_keywords)) AS all_keywords,
               (SELECT COUNT(*) FROM UNNEST(a.thematic_keywords) AS k(id) WHERE k.id = ANY(b.thematic_keywords)) AS thematic_keywords,
               (SELECT COUNT(*) FROM UNNEST(a.genres) AS g(id) WHERE g.id = ANY(b.genres)) AS genres
    ) AS overlap
    WHERE a.all_keywords && b.all_keywords OR a.directors && b.directors
),
old_ranking AS (
    SELECT film_id, similar_film_id, old_score,
           ROW_NUMBER() OVER (PARTITION BY film_id ORDER BY old_score DESC, similar_film_id) AS position
    FROM pair_scores
    WHERE old_score > 0
),
new_ranking AS (
    SELECT film_id, similar_film_id, new_score,
           ROW_NUMBER() OVER (PARTITION BY film_id ORDER BY new_score DESC, similar_film_id) AS position
    FROM pair_scores
    WHERE new_score > 0
),
positions AS (
    SELECT film_id, position FROM old_ranking WHERE position <= 10
    UNION
    SELECT film_id, position FROM new_ranking WHERE position <= 10
)
SELECT target.title AS film, f.id AS film_id, f.film_type, f.production_year, p.position,
       old_film.title AS old_recommendation, o.similar_film_id AS old_id, ROUND(o.old_score, 6) AS old_score,
       new_film.title AS new_recommendation, n.similar_film_id AS new_id, ROUND(n.new_score, 6) AS new_score
FROM target_titles AS target
LEFT JOIN film AS f ON f.title = target.title
LEFT JOIN positions AS p ON p.film_id = f.id
LEFT JOIN old_ranking AS o ON (o.film_id, o.position) = (p.film_id, p.position)
LEFT JOIN new_ranking AS n ON (n.film_id, n.position) = (p.film_id, p.position)
LEFT JOIN film AS old_film ON old_film.id = o.similar_film_id
LEFT JOIN film AS new_film ON new_film.id = n.similar_film_id
ORDER BY target.title, f.id, p.position;
