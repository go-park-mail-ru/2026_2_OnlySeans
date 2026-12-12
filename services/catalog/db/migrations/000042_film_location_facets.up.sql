ALTER TABLE film_location
    ADD COLUMN category text NOT NULL DEFAULT ''
        CHECK (category IN ('', 'building', 'nature', 'street', 'set')),
    ADD COLUMN visitable boolean NOT NULL DEFAULT false,
    ADD COLUMN country text NOT NULL DEFAULT ''
        CHECK (char_length(country) <= 100);
