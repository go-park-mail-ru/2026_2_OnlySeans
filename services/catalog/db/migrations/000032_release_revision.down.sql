DROP TRIGGER film_release_revision ON film;
DROP FUNCTION bump_film_release_revision();
ALTER TABLE film DROP COLUMN release_revision;
