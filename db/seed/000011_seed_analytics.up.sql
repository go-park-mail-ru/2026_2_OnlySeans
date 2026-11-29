INSERT INTO event_type (code, title)
VALUES ('page_view', 'Просмотр страницы'),
       ('click', 'Клик по элементу'),
       ('search', 'Поиск'),
       ('trailer_play', 'Запуск трейлера'),
       ('folder_add', 'Добавление в папку'),
       ('rating_set', 'Выставление оценки')
ON CONFLICT (code) DO NOTHING;

INSERT INTO page (path, title)
VALUES ('/', 'Главная'),
       ('/film/:id', 'Страница фильма'),
       ('/person/:id', 'Страница персоны'),
       ('/collection/:slug', 'Подборка'),
       ('/search', 'Результаты поиска'),
       ('/profile', 'Профиль пользователя')
ON CONFLICT (path) DO NOTHING;

INSERT INTO traffic_source (utm_source, utm_medium, utm_campaign)
VALUES ('vk', 'cpc', 'autumn_premieres'),
       ('yandex', 'cpc', 'brand'),
       ('telegram', 'social', NULL),
       ('direct', NULL, NULL)
ON CONFLICT (utm_source, utm_medium, utm_campaign) DO NOTHING;

INSERT INTO visitor (public_id, first_seen_at)
VALUES ('vis_8fJ2kQpL4nR7xW0a', now() - interval '20 days'),
       ('vis_Zq5TbN1cYv93MdLs', now() - interval '3 days');

WITH signed_in_visit AS (
    INSERT INTO visit (visitor_id, account_id, traffic_source_id, started_at,
                       finished_at, user_agent, ip_address)
    SELECT v.id, a.id, t.id, now() - interval '3 days',
           now() - interval '3 days' + interval '14 minutes',
           'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/141.0', '203.0.113.17'
      FROM visitor AS v, account AS a, traffic_source AS t
     WHERE v.public_id = 'vis_8fJ2kQpL4nR7xW0a'
       AND a.username = 'anna'
       AND (t.utm_source, t.utm_medium, t.utm_campaign) = ('vk', 'cpc', 'autumn_premieres')
    RETURNING id, started_at
), anonymous_visit AS (
    INSERT INTO visit (visitor_id, traffic_source_id, started_at, finished_at,
                       user_agent, ip_address)
    SELECT v.id, t.id, now() - interval '2 hours',
           now() - interval '2 hours' + interval '6 minutes',
           'Mozilla/5.0 (iPhone; CPU iPhone OS 18_2) Safari/605.1', '198.51.100.42'
      FROM visitor AS v, traffic_source AS t
     WHERE v.public_id = 'vis_Zq5TbN1cYv93MdLs'
       AND t.utm_source = 'telegram' AND t.utm_medium = 'social' AND t.utm_campaign IS NULL
    RETURNING id, started_at
), demo_visits AS (
    SELECT id, started_at, true AS signed_in FROM signed_in_visit
    UNION ALL
    SELECT id, started_at, false AS signed_in FROM anonymous_visit
), demo_events AS (
    INSERT INTO analytic_event (visit_id, event_type_id, page_id, film_id, element_code, occurred_at)
    SELECT vi.id, et.id, p.id, e.film_id, e.element_code, vi.started_at + e.time_offset
      FROM demo_visits AS vi
      JOIN (VALUES
          (true, 'page_view', '/', NULL::bigint, NULL, interval '2 seconds'),
          (true, 'film_open', '/film/:id', :demo_shawshank_id, NULL, interval '45 seconds'),
          (true, 'click', '/film/:id', :demo_shawshank_id, 'trailer_play_button', interval '70 seconds'),
          (true, 'folder_add', '/film/:id', :demo_shawshank_id, 'add_to_favorite', interval '3 minutes'),
          (false, 'search', '/search', NULL, NULL, interval '12 seconds')
      ) AS e (signed_in, event_code, page_path, film_id, element_code, time_offset)
        ON e.signed_in = vi.signed_in
      JOIN event_type AS et ON et.code = e.event_code
      JOIN page AS p ON p.path = e.page_path
)
INSERT INTO search_query (visit_id, query_text, result_count)
SELECT vi.id, q.query_text, q.result_count
  FROM anonymous_visit AS vi
 CROSS JOIN (VALUES ('побег из шоушенка', 1), ('фильмы про космос', 0))
       AS q (query_text, result_count);

INSERT INTO film_rating_daily (film_id, stat_date, rating_count, rating_sum,
                               average_score)
SELECT :demo_shawshank_id, v.stat_date, v.rating_count, v.rating_sum,
       round(v.rating_sum::numeric / v.rating_count, 2)
  FROM (VALUES (CURRENT_DATE - 2, 2, 19),
               (CURRENT_DATE - 1, 2, 20)) AS v (stat_date, rating_count, rating_sum);
