ALTER TABLE film
    ADD COLUMN release_revision bigint NOT NULL DEFAULT 0
    CHECK (release_revision >= 0);

CREATE FUNCTION bump_film_release_revision() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF COALESCE(NEW.russia_premiere_date, NEW.world_premiere_date)
           IS DISTINCT FROM COALESCE(OLD.russia_premiere_date, OLD.world_premiere_date)
       OR (NEW.russia_premiere_date IS NOT NULL)
           IS DISTINCT FROM (OLD.russia_premiere_date IS NOT NULL) THEN
        NEW.release_revision := OLD.release_revision + 1;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER film_release_revision
    BEFORE UPDATE OF world_premiere_date, russia_premiere_date ON film
    FOR EACH ROW EXECUTE FUNCTION bump_film_release_revision();
