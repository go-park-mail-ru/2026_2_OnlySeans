-- Основные титры: https://www.paramountmovies.com/movies/interstellar
BEGIN;
LOCK TABLE person IN SHARE ROW EXCLUSIVE MODE;

DO $$
DECLARE
    target_film bigint := (SELECT id FROM film WHERE original_title = 'Interstellar'
                            AND production_year = 2014 AND film_type = 'movie');
    credit record;
    target_person bigint;
    target_role bigint;
BEGIN
    IF target_film IS NULL THEN
        RETURN;
    END IF;

    FOR credit IN
        SELECT * FROM (VALUES
            ('Кристофер', 'Нолан', 'Christopher Nolan', 'director', NULL),
            ('Мэттью', 'Макконахи', 'Matthew McConaughey', 'actor', 'Купер'),
            ('Энн', 'Хэтэуэй', 'Anne Hathaway', 'actor', 'Амелия Бранд'),
            ('Джессика', 'Честейн', 'Jessica Chastain', 'actor', 'Мёрф'),
            ('Майкл', 'Кейн', 'Michael Caine', 'actor', 'Профессор Бранд')
        ) AS credits(first_name, last_name, original_name, role_code, character_name)
    LOOP
        target_person := (SELECT p.id FROM person p
                           WHERE p.original_name = credit.original_name
                              OR (NULLIF(p.original_name, '') IS NULL
                                  AND p.first_name = credit.first_name AND p.last_name = credit.last_name));
        IF target_person IS NULL THEN
            INSERT INTO person (first_name, last_name, original_name)
            VALUES (credit.first_name, credit.last_name, credit.original_name)
            RETURNING id INTO target_person;
        ELSE
            UPDATE person SET original_name = credit.original_name
             WHERE id = target_person AND NULLIF(original_name, '') IS NULL;
        END IF;

        SELECT id INTO STRICT target_role FROM role_type WHERE code = credit.role_code;
        INSERT INTO film_person (film_id, person_id, role_type_id, character_name)
        VALUES (target_film, target_person, target_role, credit.character_name)
        ON CONFLICT ON CONSTRAINT film_person_unique DO NOTHING;
    END LOOP;
END;
$$;
COMMIT;
