INSERT INTO genre (name, slug)
VALUES ('драма', 'drama'),
       ('комедия', 'comedy'),
       ('криминал', 'crime'),
       ('фантастика', 'sci-fi'),
       ('триллер', 'thriller'),
       ('боевик', 'action'),
       ('мелодрама', 'romance'),
       ('документальный', 'documentary')
ON CONFLICT (slug) DO NOTHING;

INSERT INTO country (name, iso_code)
VALUES ('США', 'US'),
       ('Россия', 'RU'),
       ('Великобритания', 'GB'),
       ('Франция', 'FR'),
       ('Япония', 'JP')
ON CONFLICT (iso_code) DO NOTHING;

INSERT INTO role_type (code, title)
VALUES ('actor', 'актёр'),
       ('director', 'режиссёр'),
       ('writer', 'сценарист'),
       ('producer', 'продюсер'),
       ('composer', 'композитор'),
       ('operator', 'оператор')
ON CONFLICT (code) DO NOTHING;

INSERT INTO account (role_id, email, username, password_hash, first_name)
SELECT r.id, v.email, v.username,
       '$2a$10$N9qo8uLOickgx2ZMRZoMyeIjZAgcfl7p92ldGxad68LJZdL17lhWy', v.first_name
  FROM (VALUES ('admin@kinopoisk.local', 'admin', 'Администратор', 'admin'),
               ('moderator@kinopoisk.local', 'moderator', 'Модератор', 'moderator'),
               ('editor@kinopoisk.local', 'editor', 'Редактор', 'editor'),
               ('anna@example.com', 'anna', 'Анна', 'reader'),
               ('ivan@example.com', 'ivan', 'Иван', 'reader'))
           AS v (email, username, first_name, role_code)
       JOIN role AS r ON r.code = v.role_code;

INSERT INTO file (storage_key, mime_type, size_bytes, created_by)
SELECT v.storage_key, v.mime_type, v.size_bytes, a.id
  FROM (VALUES ('poster/shawshank-1.jpg', 'image/jpeg', 184320),
               ('poster/shawshank-2.jpg', 'image/jpeg', 176128),
               ('still/shawshank-roof.jpg', 'image/jpeg', 240640),
               ('poster/breaking-bad-1.jpg', 'image/jpeg', 198656),
               ('cover/films-about-freedom.jpg', 'image/jpeg', 132096),
               ('avatar/anna.png', 'image/png', 40960))
           AS v (storage_key, mime_type, size_bytes)
       JOIN account AS a ON a.username = 'editor';

INSERT INTO file (external_url, mime_type, created_by)
SELECT v.external_url, 'video/mp4', a.id
  FROM (VALUES ('https://video.example.com/shawshank-trailer-1'),
               ('https://video.example.com/shawshank-trailer-2'))
           AS v (external_url)
       JOIN account AS a ON a.username = 'editor';

UPDATE account AS a
   SET avatar_file_id = f.id
  FROM file AS f
 WHERE a.username = 'anna' AND f.storage_key = 'avatar/anna.png';

WITH inserted_films AS (
    INSERT INTO film (title, original_title, film_type, production_year, duration_min,
                      age_limit, description)
    VALUES ('Побег из Шоушенка', 'The Shawshank Redemption', 'movie', 1994, 142, 16,
            'Несправедливо осуждённый банкир проводит в тюрьме Шоушенк два десятилетия, '
            'сохраняя надежду и обретая друзей.'),
           ('Дюна: Часть третья', 'Dune: Part Three', 'movie', 2026, 165, 12,
            'Третья часть экранизации романа Фрэнка Герберта.')
    RETURNING id, original_title
)
SELECT max(id) FILTER (WHERE original_title = 'The Shawshank Redemption') AS demo_shawshank_id,
       max(id) FILTER (WHERE original_title = 'Dune: Part Three') AS demo_dune_id
FROM inserted_films \gset

INSERT INTO film (title, original_title, film_type, production_year, age_limit,
                  description)
VALUES ('Во все тяжкие', 'Breaking Bad', 'series', 2008, 18,
        'Школьный учитель химии узнаёт о смертельном диагнозе и начинает '
        'производить метамфетамин, чтобы обеспечить семью.')
RETURNING id AS demo_breaking_bad_id \gset

INSERT INTO film_file (film_id, file_id, file_role, sort_order)
SELECT f.id, v.file_id, v.file_role, v.sort_order
  FROM film AS f
       JOIN (SELECT id AS file_id, 'poster' AS file_role, 1 AS sort_order
               FROM file WHERE storage_key = 'poster/shawshank-1.jpg'
              UNION ALL
             SELECT id, 'poster', 2 FROM file WHERE storage_key = 'poster/shawshank-2.jpg'
              UNION ALL
             SELECT id, 'still', 1 FROM file WHERE storage_key = 'still/shawshank-roof.jpg'
              UNION ALL
             SELECT id, 'trailer', 1
               FROM file WHERE external_url = 'https://video.example.com/shawshank-trailer-1'
              UNION ALL
             SELECT id, 'trailer', 2
               FROM file WHERE external_url = 'https://video.example.com/shawshank-trailer-2'
            ) AS v ON true
 WHERE f.id = :demo_shawshank_id;

INSERT INTO film_file (film_id, file_id, file_role, sort_order)
SELECT f.id, fl.id, 'poster', 1
  FROM film AS f, file AS fl
 WHERE f.id = :demo_breaking_bad_id
   AND fl.storage_key = 'poster/breaking-bad-1.jpg';

INSERT INTO film_genre (film_id, genre_id)
SELECT f.id, g.id
  FROM film AS f
       JOIN genre AS g ON g.slug IN ('drama', 'crime')
 WHERE f.id = :demo_shawshank_id;

INSERT INTO film_genre (film_id, genre_id)
SELECT f.id, g.id
  FROM film AS f
       JOIN genre AS g ON g.slug IN ('drama', 'crime', 'thriller')
 WHERE f.id = :demo_breaking_bad_id;

INSERT INTO film_genre (film_id, genre_id)
SELECT f.id, g.id
  FROM film AS f
       JOIN genre AS g ON g.slug = 'sci-fi'
 WHERE f.id = :demo_dune_id;

INSERT INTO film_country (film_id, country_id)
SELECT f.id, c.id
  FROM film AS f
       JOIN country AS c ON c.iso_code = 'US'
 WHERE f.id IN (:demo_shawshank_id, :demo_breaking_bad_id, :demo_dune_id);

INSERT INTO similar_film (film_id, similar_film_id)
SELECT least(a.id, b.id), greatest(a.id, b.id)
  FROM film AS a, film AS b
 WHERE a.id = :demo_shawshank_id
   AND b.id = :demo_breaking_bad_id;

UPDATE film
   SET world_premiere_date = DATE '1994-09-10',
       russia_premiere_date = DATE '1995-02-16'
 WHERE id = :demo_shawshank_id;

UPDATE film
   SET russia_premiere_date = DATE '2026-12-17'
 WHERE id = :demo_dune_id;

INSERT INTO season (film_id, season_number, title)
SELECT id, 1, 'Сезон 1' FROM film WHERE id = :demo_breaking_bad_id;

INSERT INTO episode (film_id, season_number, episode_number, title, duration_min,
                     release_date)
SELECT f.id, 1, v.episode_number, v.title, v.duration_min, v.release_date
  FROM film AS f,
       (VALUES (1, 'Пилот', 58::smallint, DATE '2008-01-20'),
               (2, 'Кошкин угол', 48::smallint, DATE '2008-01-27'))
           AS v (episode_number, title, duration_min, release_date)
 WHERE f.id = :demo_breaking_bad_id;

WITH inserted_people AS (
    INSERT INTO person (first_name, last_name, birth_date)
    VALUES ('Тим', 'Роббинс', DATE '1958-10-16'),
           ('Морган', 'Фриман', DATE '1937-06-01'),
           ('Фрэнк', 'Дарабонт', DATE '1959-01-28'),
           ('Брайан', 'Крэнстон', DATE '1956-03-07')
    RETURNING id, last_name
)
SELECT max(id) FILTER (WHERE last_name = 'Роббинс') AS demo_robbins_id,
       max(id) FILTER (WHERE last_name = 'Фриман') AS demo_freeman_id,
       max(id) FILTER (WHERE last_name = 'Дарабонт') AS demo_darabont_id,
       max(id) FILTER (WHERE last_name = 'Крэнстон') AS demo_cranston_id
FROM inserted_people \gset

INSERT INTO film_person (film_id, person_id, role_type_id, character_name)
SELECT f.id, p.id, r.id, 'Энди Дюфрейн'
  FROM film AS f, person AS p, role_type AS r
 WHERE f.id = :demo_shawshank_id
   AND p.id = :demo_robbins_id AND r.code = 'actor';

INSERT INTO film_person (film_id, person_id, role_type_id, character_name)
SELECT f.id, p.id, r.id, 'Эллис Бойд Реддинг'
  FROM film AS f, person AS p, role_type AS r
 WHERE f.id = :demo_shawshank_id
   AND p.id = :demo_freeman_id AND r.code = 'actor';

INSERT INTO film_person (film_id, person_id, role_type_id, character_name)
SELECT f.id, p.id, r.id, NULL
  FROM film AS f, person AS p, role_type AS r
 WHERE f.id = :demo_shawshank_id
   AND p.id = :demo_darabont_id AND r.code = 'director';

INSERT INTO film_person (film_id, person_id, role_type_id, character_name)
SELECT f.id, p.id, r.id, 'Уолтер Уайт'
  FROM film AS f, person AS p, role_type AS r
 WHERE f.id = :demo_breaking_bad_id
   AND p.id = :demo_cranston_id AND r.code = 'actor';

INSERT INTO film_rating (account_id, film_id, score)
SELECT a.id, f.id, 10
  FROM account AS a, film AS f
 WHERE a.username = 'anna' AND f.id = :demo_shawshank_id;

INSERT INTO film_rating (account_id, film_id, score)
SELECT a.id, f.id, 9
  FROM account AS a, film AS f
 WHERE a.username = 'ivan' AND f.id = :demo_shawshank_id;

UPDATE film_rating AS r
   SET score = 10
  FROM account AS a, film AS f
 WHERE r.account_id = a.id AND r.film_id = f.id
   AND a.username = 'ivan' AND f.id = :demo_shawshank_id;

WITH demo_review AS (
    INSERT INTO review (account_id, film_id, title, content, contains_spoilers)
    SELECT a.id, :demo_shawshank_id, 'Надежда — хорошая вещь',
           'Фильм о том, что человека нельзя лишить внутренней свободы. '
           'Актёрская работа Тима Роббинса и Моргана Фримана держит внимание '
           'все два с лишним часа, а финал остаётся одним из самых сильных в кино.',
           false
    FROM account AS a
    WHERE a.username = 'anna'
    RETURNING id
)
INSERT INTO moderation_task (review_id, status, source, model_name, model_score,
                             reason, decided_at)
SELECT r.id, 'approved', 'auto', 'toxicity-ru-v1', 0.031,
       'Токсичности не обнаружено', now()
FROM demo_review AS r;

INSERT INTO folder (account_id, title, folder_type)
SELECT a.id, t.title, t.folder_type
  FROM account AS a
       CROSS JOIN (VALUES ('Избранное', 'favorite'),
                          ('Буду смотреть', 'watch_later'),
                          ('Просмотренные', 'watched'),
                          ('Любимые персоны', 'person')) AS t (title, folder_type)
 WHERE a.username IN ('admin', 'moderator', 'editor', 'anna', 'ivan');

INSERT INTO folder_item (folder_id, film_id)
SELECT fo.id, fi.id
  FROM folder AS fo
       JOIN account AS a ON a.id = fo.account_id
       JOIN film AS fi ON fi.id = :demo_shawshank_id
 WHERE a.username = 'anna' AND fo.folder_type = 'favorite';

INSERT INTO folder_item (folder_id, person_id)
SELECT fo.id, p.id
  FROM folder AS fo
       JOIN account AS a ON a.id = fo.account_id
       JOIN person AS p ON p.id = :demo_freeman_id
 WHERE a.username = 'anna' AND fo.folder_type = 'person';

INSERT INTO release_subscription (account_id, film_id)
SELECT a.id, f.id
  FROM account AS a, film AS f
 WHERE a.username = 'anna' AND f.id = :demo_dune_id;

INSERT INTO collection (title, slug, description, cover_file_id)
SELECT 'Фильмы о свободе', 'films-about-freedom',
       'Подборка о тех, кто не сдаётся.', f.id
  FROM file AS f
 WHERE f.storage_key = 'cover/films-about-freedom.jpg';

INSERT INTO collection_film (collection_id, film_id, position)
SELECT c.id, f.id, 1
  FROM collection AS c, film AS f
 WHERE c.slug = 'films-about-freedom'
   AND f.id = :demo_shawshank_id;

INSERT INTO collection_film (collection_id, film_id, position)
SELECT c.id, f.id, 2
  FROM collection AS c, film AS f
 WHERE c.slug = 'films-about-freedom' AND f.id = :demo_breaking_bad_id;

INSERT INTO notification (account_id, message)
SELECT a.id, 'Фильм "Дюна: Часть третья" выходит в прокат 17 декабря.'
  FROM account AS a
 WHERE a.username = 'anna';

INSERT INTO film_discussion (title)
VALUES ('Что посмотреть на выходных?')
RETURNING id AS demo_general_topic_id \gset

INSERT INTO discussion_message (discussion_id, account_id, message_text)
SELECT :demo_general_topic_id, id, 'Посоветуйте фильм для семейного просмотра.'
FROM account WHERE username = 'ivan';

INSERT INTO film_discussion (film_id, title)
VALUES (:demo_shawshank_id, 'Обсуждение финала')
RETURNING id AS demo_film_topic_id \gset

INSERT INTO discussion_message (discussion_id, account_id, message_text)
SELECT :demo_film_topic_id, id, 'Как вам последняя сцена фильма?'
FROM account WHERE username = 'anna'
RETURNING id AS demo_topic_message_id \gset

INSERT INTO discussion_message (discussion_id, account_id, message_text, reply_to_message_id)
SELECT :demo_film_topic_id, id, 'Финал мне запомнился больше всего.', :demo_topic_message_id
FROM account WHERE username = 'ivan';

INSERT INTO discussion_reaction (message_id, account_id, emoji)
SELECT :demo_topic_message_id, id, '👍' FROM account WHERE username = 'ivan';

INSERT INTO moderation_task (message_id, status, source, model_name, model_score)
VALUES (:demo_topic_message_id, 'pending', 'auto', 'toxicity-ru-v1', 0.412);

INSERT INTO account_ban (account_id, moderator_id, reason, active_during)
SELECT target.id, moder.id, 'Оскорбления в обсуждении фильма',
       tstzrange(now(), now() + interval '7 days')
  FROM account AS target, account AS moder
 WHERE target.username = 'ivan' AND moder.username = 'moderator';

INSERT INTO demo_films (id, title)
SELECT id, title FROM film
WHERE id IN (:demo_shawshank_id, :demo_dune_id, :demo_breaking_bad_id);
