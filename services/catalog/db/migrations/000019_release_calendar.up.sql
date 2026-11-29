BEGIN;
ALTER TABLE film ADD COLUMN world_premiere_date date
    CHECK (world_premiere_date BETWEEN DATE '1888-01-01' AND DATE '2200-01-01');
ALTER TABLE film ADD COLUMN russia_premiere_date date
    CHECK (russia_premiere_date BETWEEN DATE '1888-01-01' AND DATE '2200-01-01');
UPDATE film f SET
    world_premiere_date = (SELECT min(r.release_date) FROM film_release r
        WHERE r.film_id=f.id AND r.release_type='world_premiere'),
    russia_premiere_date = (SELECT min(r.release_date) FROM film_release r
        JOIN country c ON c.id=r.country_id
        WHERE r.film_id=f.id AND r.release_type='cinema' AND c.iso_code='RU');
DO $$ BEGIN
    IF to_regclass(format('%I.film_calendar_date_archive',current_schema())) IS NOT NULL THEN
        UPDATE film f SET world_premiere_date=a.world_premiere_date,russia_premiere_date=a.russia_premiere_date
        FROM film_calendar_date_archive a WHERE a.film_id=f.id;
        DROP TABLE film_calendar_date_archive;
    END IF;
END $$;
CREATE INDEX film_russia_premiere_idx ON film (russia_premiere_date, id)
    WHERE russia_premiere_date IS NOT NULL;
ALTER TABLE notification ADD COLUMN film_id bigint REFERENCES film(id) ON DELETE SET NULL;
ALTER TABLE notification ADD COLUMN notification_type text;
DO $$ BEGIN
 IF to_regclass(format('%I.notification_release_archive',current_schema())) IS NOT NULL THEN
  UPDATE notification n SET film_id=a.film_id,notification_type=a.notification_type
  FROM notification_release_archive a WHERE a.notification_id=n.id;
  DROP TABLE notification_release_archive;
 END IF;
END $$;
CREATE UNIQUE INDEX notification_release_once_idx ON notification (account_id, film_id, notification_type)
    WHERE film_id IS NOT NULL;
COMMIT;
