DELETE FROM search_query;
DELETE FROM analytic_event;
DELETE FROM visit;
DELETE FROM visitor;
DELETE FROM traffic_source;
DELETE FROM page;
DELETE FROM event_type WHERE code IN ('page_view', 'click', 'search', 'trailer_play', 'folder_add', 'rating_set');
DELETE FROM film_rating_daily;
