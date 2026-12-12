ALTER TABLE film_location
    ADD COLUMN IF NOT EXISTS category text NOT NULL DEFAULT ''
        CHECK (category IN ('', 'building', 'nature', 'street', 'set')),
    ADD COLUMN IF NOT EXISTS visitable boolean NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS country text NOT NULL DEFAULT ''
        CHECK (char_length(country) <= 100);
