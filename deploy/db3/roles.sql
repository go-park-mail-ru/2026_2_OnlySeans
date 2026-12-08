\set ON_ERROR_STOP on
BEGIN;
SELECT current_database() AS database_name \gset
SELECT 'CREATE ROLE onlyseans_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'onlyseans_app') \gexec
ALTER ROLE onlyseans_app NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS NOINHERIT;
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_auth_members
        WHERE member = (SELECT oid FROM pg_roles WHERE rolname = 'onlyseans_app')
    ) THEN
        RAISE EXCEPTION 'Runtime role must not have role memberships';
    END IF;
END;
$$;
ALTER ROLE onlyseans_app PASSWORD :'app_password';
ALTER ROLE onlyseans_app CONNECTION LIMIT 40;
ALTER ROLE onlyseans_app SET statement_timeout = '2s';
ALTER ROLE onlyseans_app SET lock_timeout = '500ms';
ALTER ROLE onlyseans_app SET idle_in_transaction_session_timeout = '10s';
REVOKE ALL ON DATABASE :"database_name" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"database_name" TO onlyseans_app;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO onlyseans_app;
REVOKE ALL PRIVILEGES ON ALL TABLES IN SCHEMA public FROM onlyseans_app;
REVOKE ALL PRIVILEGES ON ALL SEQUENCES IN SCHEMA public FROM onlyseans_app;

GRANT SELECT ON role, permission, role_permission, genre, country, role_type,
 event_type, page, traffic_source, collection, collection_film, film_genre, film_country, film_person,
 season, episode, similar_film TO onlyseans_app;
GRANT SELECT, INSERT, UPDATE ON account, review, notification, visitor, folder TO onlyseans_app;
GRANT SELECT, INSERT ON visit, analytic_event TO onlyseans_app;
GRANT SELECT, INSERT, DELETE ON folder_item TO onlyseans_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON film, person, film_rating, file, film_file,
 release_subscription, file_cleanup_queue, object_deletion_queue TO onlyseans_app;
GRANT INSERT ON film_rating_history, film_revision, review_revision,
 account_role_history TO onlyseans_app;

SELECT format('GRANT USAGE ON SEQUENCE %s TO onlyseans_app', pg_get_serial_sequence(
 format('%I.%I', table_schema, table_name), column_name))
FROM information_schema.columns
WHERE table_schema = 'public'
 AND is_identity = 'YES'
 AND has_table_privilege('onlyseans_app', format('%I.%I', table_schema, table_name), 'INSERT')
 AND pg_get_serial_sequence(format('%I.%I', table_schema, table_name), column_name) IS NOT NULL
\gexec

CREATE EXTENSION IF NOT EXISTS pg_stat_statements;
CREATE SCHEMA IF NOT EXISTS db3_probe;
CREATE TABLE IF NOT EXISTS db3_probe.lock_row (id integer PRIMARY KEY, value integer NOT NULL);
INSERT INTO db3_probe.lock_row VALUES (1, 0) ON CONFLICT DO NOTHING;
GRANT USAGE ON SCHEMA db3_probe TO onlyseans_app;
GRANT SELECT, UPDATE ON db3_probe.lock_row TO onlyseans_app;
COMMIT;
