WITH saved AS (
    INSERT INTO dev_seed_poster_order (version, stage, film_id, file_id, created_at, old_order, shifted_order)
    SELECT 1, 14, poster.film_id, poster.file_id, poster.created_at, poster.sort_order, poster.sort_order + 20
    FROM film_file AS poster
    JOIN demo_films AS demo ON demo.id = poster.film_id
    WHERE poster.file_role = 'poster'
    RETURNING film_id, file_id, shifted_order
)
UPDATE film_file AS poster
SET sort_order = saved.shifted_order
FROM saved
WHERE (poster.film_id, poster.file_id) = (saved.film_id, saved.file_id);

WITH posters AS (
    SELECT demo.id AS film_id,
           'https://avatars.mds.yandex.net/get-kinopoisk-image/' || v.image_path AS external_url
    FROM (VALUES ('Побег из Шоушенка', '1599028/0b76b2a2-d1c7-4f04-a284-80ff7bb709a4/600x900'),
           ('Дюна: Часть третья', '4483445/556cc7b7-d4cc-4b12-ada6-126238fdfd8a/600x900'),
           ('Во все тяжкие', '1900788/fb35416f-3b0d-4b96-bc65-cf6923f9e329/600x900'),
           ('Зелёная миля', '1599028/4057c4b8-8208-4a04-b169-26b0661453e3/600x900'),
           ('Форрест Гамп', '1599028/3560b757-9b95-45ec-af8c-623972370f9d/600x900'),
           ('Интерстеллар', '1600647/430042eb-ee69-4818-aed0-a312400a26bf/600x900'),
           ('Начало', '1629390/8ab9a119-dd74-44f0-baec-0629797483d7/600x900'),
           ('Остров проклятых', '4303601/617303b7-cfa7-4273-bd1d-63974bf68927/600x900'),
           ('Король Лев', '1704946/60aa1abc-b754-4817-ad9c-0bcda427a12b/600x900'),
           ('Один дома', '6201401/022a58e3-5b9b-411b-bfb3-09fedb700401/600x900'),
           ('Иван Васильевич меняет профессию', '6201401/a7ef44b8-1983-4992-a889-da6f87a3f559/600x900'),
           ('Джентльмены', '1599028/637271d5-61b4-4e46-ac83-6d07494c7645/600x900'),
           ('Шерлок', '1629390/f28c1ea2-47b0-49d5-b11c-9608744f0233/600x900')) AS v(title, image_path)
    JOIN demo_films AS demo ON demo.title = v.title
), inserted AS (
    INSERT INTO file (external_url, mime_type)
    SELECT external_url, 'image/jpeg' FROM posters
    ON CONFLICT (external_url) DO NOTHING
    RETURNING id, external_url
)
INSERT INTO film_file (film_id, file_id, file_role, sort_order)
SELECT poster.film_id, COALESCE(inserted.id, existing.id), 'poster', 1
FROM posters AS poster
LEFT JOIN inserted ON inserted.external_url = poster.external_url
LEFT JOIN file AS existing ON existing.external_url = poster.external_url;

UPDATE collection
SET cover_file_id = (
    SELECT file_id FROM film_file
    WHERE film_id = :demo_shawshank_id AND file_role = 'poster' AND sort_order = 1
)
WHERE slug = 'films-about-freedom';
