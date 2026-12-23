CREATE TABLE IF NOT EXISTS film_location (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    film_id     bigint NOT NULL REFERENCES film (id) ON DELETE CASCADE,
    name        text NOT NULL CHECK (length(btrim(name)) > 0),
    kind        text NOT NULL CHECK (kind IN ('filming', 'story', 'both')),
    description text NOT NULL DEFAULT '',
    address     text,
    latitude    double precision,
    longitude   double precision,
    sort_order  integer NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    published   boolean NOT NULL DEFAULT false,
    CONSTRAINT film_location_coordinates_check CHECK (
        (latitude IS NULL AND longitude IS NULL) OR
        (latitude IS NOT NULL AND longitude IS NOT NULL AND
         latitude BETWEEN -90 AND 90 AND longitude BETWEEN -180 AND 180)
    )
);

CREATE INDEX IF NOT EXISTS film_location_film_order_idx ON film_location (film_id, sort_order, id);
