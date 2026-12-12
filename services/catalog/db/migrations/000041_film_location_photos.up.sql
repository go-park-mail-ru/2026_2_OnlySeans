CREATE TABLE IF NOT EXISTS film_location_photo (
    film_location_id bigint NOT NULL REFERENCES film_location (id) ON DELETE CASCADE,
    sort_order       integer NOT NULL CHECK (sort_order >= 0),
    photo_url        text NOT NULL CHECK (length(btrim(photo_url)) > 0),
    PRIMARY KEY (film_location_id, sort_order)
);
