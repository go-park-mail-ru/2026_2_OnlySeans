INSERT INTO event_type (code, title)
VALUES ('film_open', 'Открытие карточки фильма')
ON CONFLICT (code) DO NOTHING;
