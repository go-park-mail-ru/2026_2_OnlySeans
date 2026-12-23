CREATE TABLE recommendation_keyword_exclusion (
    keyword_name text PRIMARY KEY,
    CHECK (keyword_name <> '' AND keyword_name = LOWER(BTRIM(keyword_name)))
);

INSERT INTO recommendation_keyword_exclusion (keyword_name) VALUES
    ('woman director'),
    ('product placement'),
    ('aftercreditsstinger'),
    ('duringcreditsstinger'),
    ('beforecreditsstinger'),
    ('post-credits scene'),
    ('animated credits'),
    ('remake'),
    ('remakes'),
    ('reboot'),
    ('prequel'),
    ('sequel'),
    ('spin-off'),
    ('spinoff'),
    ('live action remake'),
    ('animated remake'),
    ('horror remake');
