BEGIN;

CREATE TABLE IF NOT EXISTS film_release (
    film_id      bigint      NOT NULL,
    country_id   bigint      NOT NULL,
    release_type text        NOT NULL,
    release_date date        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT film_release_pkey
        PRIMARY KEY (film_id, country_id, release_type, release_date),
    CONSTRAINT film_release_film_id_fkey FOREIGN KEY (film_id)
        REFERENCES film (id) ON DELETE CASCADE,
    CONSTRAINT film_release_country_id_fkey FOREIGN KEY (country_id)
        REFERENCES country (id) ON DELETE RESTRICT,
    CONSTRAINT film_release_release_type_check
        CHECK (release_type IN ('world_premiere', 'cinema', 'digital', 'tv', 'festival')),
    CONSTRAINT film_release_release_date_check
        CHECK (release_date BETWEEN DATE '1888-01-01' AND DATE '2200-01-01')
);

CREATE TRIGGER film_release_set_updated_at
    BEFORE UPDATE ON film_release
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

COMMIT;
