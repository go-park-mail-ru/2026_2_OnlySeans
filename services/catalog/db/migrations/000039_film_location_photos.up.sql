CREATE TABLE film_location_photo (
    film_location_id bigint NOT NULL REFERENCES film_location (id) ON DELETE CASCADE,
    sort_order       integer NOT NULL CHECK (sort_order >= 0),
    photo_url        text NOT NULL CHECK (length(btrim(photo_url)) > 0),
    PRIMARY KEY (film_location_id, sort_order)
);

INSERT INTO film_location_photo (film_location_id, sort_order, photo_url)
SELECT id, 0, photo_url
FROM film_location
WHERE NULLIF(btrim(photo_url), '') IS NOT NULL;

CREATE FUNCTION sync_film_location_photo() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' AND NEW.photo_url IS NOT DISTINCT FROM OLD.photo_url THEN
        RETURN NEW;
    END IF;
    IF NULLIF(btrim(NEW.photo_url), '') IS NULL THEN
        DELETE FROM film_location_photo WHERE film_location_id = NEW.id AND sort_order = 0;
    ELSE
        INSERT INTO film_location_photo (film_location_id, sort_order, photo_url)
        VALUES (NEW.id, 0, NEW.photo_url)
        ON CONFLICT (film_location_id, sort_order) DO UPDATE SET photo_url = EXCLUDED.photo_url;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER film_location_sync_photo
AFTER INSERT OR UPDATE OF photo_url ON film_location
FOR EACH ROW EXECUTE FUNCTION sync_film_location_photo();
