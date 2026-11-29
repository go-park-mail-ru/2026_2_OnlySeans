CREATE OR REPLACE FUNCTION require_film_premiere() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    available_on date;
BEGIN
    IF TG_TABLE_NAME = 'folder_item' THEN
        IF NOT EXISTS (SELECT 1 FROM folder WHERE id = NEW.folder_id AND folder_type = 'watched') THEN
            RETURN NEW;
        END IF;
    END IF;

    SELECT COALESCE(LEAST(world_premiere_date, russia_premiere_date), make_date(production_year, 1, 1))
      INTO available_on FROM film WHERE id = NEW.film_id FOR SHARE;
    IF available_on > (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Moscow')::date THEN
        RAISE EXCEPTION 'film has not premiered' USING ERRCODE = '23514', CONSTRAINT = 'film_premiere_required';
    END IF;
    RETURN NEW;
END;
$$;

CREATE OR REPLACE TRIGGER check_rating_premiere BEFORE INSERT OR UPDATE OF score, film_id ON film_rating
    FOR EACH ROW EXECUTE FUNCTION require_film_premiere();
CREATE OR REPLACE TRIGGER check_review_premiere BEFORE INSERT OR UPDATE OF title, content, contains_spoilers, film_id ON review
    FOR EACH ROW EXECUTE FUNCTION require_film_premiere();
CREATE OR REPLACE TRIGGER check_watched_premiere BEFORE INSERT OR UPDATE OF folder_id, film_id ON folder_item
    FOR EACH ROW EXECUTE FUNCTION require_film_premiere();
