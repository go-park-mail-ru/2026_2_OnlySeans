--
-- PostgreSQL database dump
--

\restrict LhTTo8F8vNBruJGqgOVUuom2r2s8dHEHhs7hx9OpfdRa1Q0ainCAsrWjL35Mw9N

-- Dumped from database version 18.1 (Debian 18.1-1.pgdg13+2)
-- Dumped by pg_dump version 18.7 (Ubuntu 18.7-0ubuntu0.26.04.1)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET transaction_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: btree_gist; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS btree_gist WITH SCHEMA public;


--
-- Name: EXTENSION btree_gist; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION btree_gist IS 'support for indexing common datatypes in GiST';


--
-- Name: pg_trgm; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public;


--
-- Name: EXTENSION pg_trgm; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION pg_trgm IS 'text similarity measurement and index searching based on trigrams';


--
-- Name: anonymize_account(bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.anonymize_account(target_id bigint) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    UPDATE account
       SET email          = 'deleted_' || target_id || '@deleted.invalid',
           username       = 'deleted_' || target_id,
           password_hash  = repeat('x', 20),
           first_name     = NULL,
           gender         = NULL,
           birth_date     = NULL,
           bio            = NULL,
           avatar_file_id = NULL,
           is_private     = true,
           deleted_at     = now()
     WHERE id = target_id
       AND deleted_at IS NULL;
END;
$$;


--
-- Name: FUNCTION anonymize_account(target_id bigint); Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON FUNCTION public.anonymize_account(target_id bigint) IS 'Мягкое удаление учётной записи: персональные данные стираются, рецензии и оценки остаются.';


--
-- Name: bump_film_release_revision(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.bump_film_release_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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


--
-- Name: current_account_id(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.current_account_id() RETURNS bigint
    LANGUAGE plpgsql STABLE
    AS $$
DECLARE
    raw_value text := current_setting('app.account_id', true);
BEGIN
    IF raw_value IS NULL OR raw_value = '' THEN
        RETURN NULL;
    END IF;

    RETURN raw_value::bigint;
END;
$$;


--
-- Name: FUNCTION current_account_id(); Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON FUNCTION public.current_account_id() IS 'Идентификатор пользователя, от имени которого выполняется запрос. Приложение задаёт его через SET LOCAL app.account_id.';


--
-- Name: enqueue_deleted_object(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.enqueue_deleted_object() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF OLD.storage_key IS NOT NULL THEN
  INSERT INTO object_deletion_queue(bucket,storage_key,storage_endpoint) VALUES(OLD.storage_bucket,OLD.storage_key,OLD.storage_endpoint);
 END IF;
 RETURN NULL;
END;
$$;


--
-- Name: enqueue_detached_file(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.enqueue_detached_file() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE old_id bigint;
BEGIN
 old_id := (to_jsonb(OLD)->>TG_ARGV[0])::bigint;
 IF old_id IS NOT NULL AND (TG_OP='DELETE' OR old_id IS DISTINCT FROM (to_jsonb(NEW)->>TG_ARGV[0])::bigint) THEN
  INSERT INTO file_cleanup_queue(file_id) SELECT id FROM file WHERE id=old_id ON CONFLICT DO NOTHING;
 END IF;
 RETURN NULL;
END;
$$;


--
-- Name: file_has_references(bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.file_has_references(target bigint) RETURNS boolean
    LANGUAGE plpgsql
    AS $_$
DECLARE ref record; found boolean;
BEGIN
    FOR ref IN
        SELECT n.nspname,t.relname,a.attname
        FROM pg_constraint c JOIN pg_class t ON t.oid=c.conrelid
        JOIN pg_namespace n ON n.oid=t.relnamespace
        JOIN pg_attribute a ON a.attrelid=t.oid AND a.attnum=c.conkey[1]
        WHERE c.contype='f' AND c.confrelid='file'::regclass
          AND c.conrelid<>'file_cleanup_queue'::regclass
    LOOP
        EXECUTE format('SELECT EXISTS(SELECT 1 FROM %I.%I WHERE %I=$1)',ref.nspname,ref.relname,ref.attname)
        INTO found USING target;
        IF found THEN RETURN true; END IF;
    END LOOP;
    RETURN false;
END;
$_$;


--
-- Name: require_film_premiere(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.require_film_premiere() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    available_on date;
BEGIN
    IF TG_TABLE_NAME = 'folder_item' THEN
        IF NOT EXISTS (SELECT 1 FROM folder WHERE id = NEW.folder_id AND folder_type = 'watched') THEN
            RETURN NEW;
        END IF;
    END IF;

    SELECT COALESCE(LEAST(world_premiere_date, russia_premiere_date), make_date(production_year, 1, 1))
      INTO available_on FROM film WHERE id = NEW.film_id FOR SHARE;
    IF available_on > (CURRENT_TIMESTAMP AT TIME ZONE 'Europe/Moscow')::date THEN
        RAISE EXCEPTION 'film has not premiered' USING ERRCODE = '23514', CONSTRAINT = 'film_premiere_required';
    END IF;
    RETURN NEW;
END;
$$;


--
-- Name: set_updated_at(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.set_updated_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$$;


--
-- Name: write_account_role_history(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.write_account_role_history() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF tg_op = 'INSERT' THEN
        INSERT INTO account_role_history (account_id, old_role_id, new_role_id,
                                          changed_by)
        VALUES (NEW.id, NULL, NEW.role_id, current_account_id());
    ELSIF NEW.role_id <> OLD.role_id THEN
        INSERT INTO account_role_history (account_id, old_role_id, new_role_id,
                                          changed_by)
        VALUES (NEW.id, OLD.role_id, NEW.role_id, current_account_id());
    END IF;

    RETURN NEW;
END;
$$;


--
-- Name: write_film_rating_history(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.write_film_rating_history() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF tg_op = 'INSERT' THEN
        INSERT INTO film_rating_history (account_id, film_id, old_score, new_score)
        VALUES (NEW.account_id, NEW.film_id, NULL, NEW.score);
    ELSIF NEW.score <> OLD.score THEN
        INSERT INTO film_rating_history (account_id, film_id, old_score, new_score)
        VALUES (NEW.account_id, NEW.film_id, OLD.score, NEW.score);
    END IF;

    RETURN NEW;
END;
$$;


--
-- Name: write_film_revision(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.write_film_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.title IS DISTINCT FROM NEW.title
       OR OLD.original_title IS DISTINCT FROM NEW.original_title
       OR OLD.film_type IS DISTINCT FROM NEW.film_type
       OR OLD.production_year IS DISTINCT FROM NEW.production_year
       OR OLD.duration_min IS DISTINCT FROM NEW.duration_min
       OR OLD.age_limit IS DISTINCT FROM NEW.age_limit
       OR OLD.description IS DISTINCT FROM NEW.description THEN
        INSERT INTO film_revision (film_id, changed_by, title, original_title,
                                   film_type, production_year, duration_min,
                                   age_limit, description, created_at)
        VALUES (OLD.id, current_account_id(), OLD.title, OLD.original_title,
                OLD.film_type, OLD.production_year, OLD.duration_min,
                OLD.age_limit, OLD.description, OLD.updated_at);
    END IF;

    RETURN NEW;
END;
$$;


--
-- Name: write_review_revision(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.write_review_revision() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF OLD.title IS DISTINCT FROM NEW.title
       OR OLD.content IS DISTINCT FROM NEW.content
       OR OLD.contains_spoilers IS DISTINCT FROM NEW.contains_spoilers THEN
        INSERT INTO review_revision (review_id, title, content,
                                     contains_spoilers, created_at)
        VALUES (OLD.id, OLD.title, OLD.content, OLD.contains_spoilers,
                OLD.updated_at);
    END IF;

    RETURN NEW;
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: account; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.account (
    id bigint NOT NULL,
    role_id bigint NOT NULL,
    email text NOT NULL,
    username text NOT NULL,
    password_hash text NOT NULL,
    first_name text,
    gender text,
    birth_date date,
    bio text,
    is_private boolean DEFAULT false NOT NULL,
    deleted_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    avatar_file_id bigint,
    preferences jsonb DEFAULT '{}'::jsonb NOT NULL,
    CONSTRAINT account_anonymized_check CHECK (((deleted_at IS NULL) OR ((first_name IS NULL) AND (gender IS NULL) AND (birth_date IS NULL) AND (bio IS NULL)))),
    CONSTRAINT account_avatar_anonymized_check CHECK (((deleted_at IS NULL) OR (avatar_file_id IS NULL))),
    CONSTRAINT account_bio_check CHECK ((length(bio) <= 2000)),
    CONSTRAINT account_birth_date_check CHECK ((birth_date > '1900-01-01'::date)),
    CONSTRAINT account_email_check CHECK (((email ~ '^[^@[:space:]]+@[^@[:space:]]+\.[^@[:space:]]+$'::text) AND (length(email) <= 254))),
    CONSTRAINT account_first_name_check CHECK (((length(first_name) >= 1) AND (length(first_name) <= 64))),
    CONSTRAINT account_gender_check CHECK ((gender = ANY (ARRAY['male'::text, 'female'::text]))),
    CONSTRAINT account_password_hash_check CHECK (((length(password_hash) >= 20) AND (length(password_hash) <= 255))),
    CONSTRAINT account_username_check CHECK ((((length(username) >= 2) AND (length(username) <= 32)) AND (username = btrim(username))))
);


--
-- Name: TABLE account; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.account IS 'Учётная запись и профиль. Удаление мягкое: заполняется deleted_at, персональные данные стираются.';


--
-- Name: COLUMN account.deleted_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.account.deleted_at IS 'Момент удаления учётной записи. NULL — запись активна.';


--
-- Name: CONSTRAINT account_username_check ON account; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON CONSTRAINT account_username_check ON public.account IS 'Имя от 2 до 32 символов без пробелов по краям. Допустимые символы проверяет бэкенд.';


--
-- Name: account_ban; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.account_ban (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    moderator_id bigint NOT NULL,
    reason text NOT NULL,
    active_during tstzrange NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT account_ban_active_during_check CHECK ((NOT isempty(active_during))),
    CONSTRAINT account_ban_reason_check CHECK (((length(reason) >= 3) AND (length(reason) <= 1000))),
    CONSTRAINT account_ban_self_check CHECK ((account_id <> moderator_id))
);


--
-- Name: TABLE account_ban; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.account_ban IS 'Блокировка пользователя на период. EXCLUDE запрещает пересекающиеся блокировки одного пользователя.';


--
-- Name: COLUMN account_ban.active_during; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.account_ban.active_during IS 'Период действия. Верхняя граница пустая — блокировка бессрочная.';


--
-- Name: account_ban_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.account_ban ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.account_ban_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: account_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.account ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.account_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: account_role_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.account_role_history (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    old_role_id bigint,
    new_role_id bigint NOT NULL,
    changed_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT account_role_history_change_check CHECK (((old_role_id IS NULL) OR (old_role_id <> new_role_id)))
);


--
-- Name: TABLE account_role_history; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.account_role_history IS 'История назначения ролей: когда и кем пользователю выдана роль. Пустая прежняя роль означает регистрацию.';


--
-- Name: account_role_history_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.account_role_history ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.account_role_history_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: analytic_event; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.analytic_event (
    id bigint NOT NULL,
    visit_id bigint NOT NULL,
    event_type_id bigint NOT NULL,
    page_id bigint,
    film_id bigint,
    person_id bigint,
    collection_id bigint,
    element_code text,
    occurred_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT analytic_event_element_code_check CHECK ((element_code ~ '^[a-z0-9_-]{2,64}$'::text)),
    CONSTRAINT analytic_event_object_check CHECK ((num_nonnulls(film_id, person_id, collection_id) <= 1)),
    CONSTRAINT analytic_event_occurred_at_check CHECK ((occurred_at >= '2020-01-01 00:00:00+00'::timestamp with time zone))
);


--
-- Name: TABLE analytic_event; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.analytic_event IS 'Событие с фронта: просмотр страницы, клик по элементу, поиск. Строки не изменяются.';


--
-- Name: COLUMN analytic_event.element_code; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.analytic_event.element_code IS 'Код элемента интерфейса, по которому кликнули, например poster_play или add_to_favorite.';


--
-- Name: COLUMN analytic_event.occurred_at; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.analytic_event.occurred_at IS 'Момент события на стороне клиента; created_at -- момент записи на сервере.';


--
-- Name: analytic_event_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.analytic_event ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.analytic_event_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: calendar_schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.calendar_schema_migrations (
    version integer NOT NULL,
    applied_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: collection; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.collection (
    id bigint NOT NULL,
    title text NOT NULL,
    slug text NOT NULL,
    description text,
    cover_file_id bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT collection_description_check CHECK ((length(description) <= 2000)),
    CONSTRAINT collection_slug_check CHECK ((slug ~ '^[a-z0-9-]{3,128}$'::text)),
    CONSTRAINT collection_title_check CHECK (((length(title) >= 3) AND (length(title) <= 255)))
);


--
-- Name: TABLE collection; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.collection IS 'Подборка фильмов, например "Лучшее за 2025 год".';


--
-- Name: collection_film; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.collection_film (
    collection_id bigint NOT NULL,
    film_id bigint NOT NULL,
    "position" smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT collection_film_position_check CHECK (("position" > 0))
);


--
-- Name: TABLE collection_film; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.collection_film IS 'Фильмы в подборке с порядком показа.';


--
-- Name: collection_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.collection ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.collection_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: country; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.country (
    id bigint NOT NULL,
    name text NOT NULL,
    iso_code text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT country_iso_code_check CHECK ((iso_code ~ '^[A-Z]{2}$'::text)),
    CONSTRAINT country_name_check CHECK (((length(name) >= 2) AND (length(name) <= 128)))
);


--
-- Name: TABLE country; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.country IS 'Справочник стран, код по ISO 3166-1 alpha-2.';


--
-- Name: country_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.country ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.country_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: discussion_like; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.discussion_like (
    discussion_id bigint NOT NULL,
    account_id bigint NOT NULL
);


--
-- Name: discussion_message; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.discussion_message (
    id bigint NOT NULL,
    discussion_id bigint NOT NULL,
    account_id bigint NOT NULL,
    message_text text NOT NULL,
    deleted_at timestamp with time zone,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    quote_id bigint,
    CONSTRAINT discussion_message_deleted_pair_check CHECK (((deleted_at IS NULL) = (deleted_by IS NULL))),
    CONSTRAINT discussion_message_message_text_check CHECK ((length(message_text) <= 4000))
);


--
-- Name: TABLE discussion_message; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.discussion_message IS 'Сообщение в теме обсуждения фильма';


--
-- Name: COLUMN discussion_message.deleted_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.discussion_message.deleted_by IS 'Кто удалил: если совпадает с account_id — сам автор, иначе модератор.';


--
-- Name: discussion_message_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.discussion_message ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.discussion_message_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: discussion_photo; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.discussion_photo (
    message_id bigint NOT NULL,
    "position" smallint NOT NULL,
    content bytea NOT NULL,
    CONSTRAINT discussion_photo_content_check CHECK (((octet_length(content) >= 1) AND (octet_length(content) <= 3145728))),
    CONSTRAINT discussion_photo_position_check CHECK ((("position" >= 0) AND ("position" <= 9)))
);


--
-- Name: discussion_reaction; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.discussion_reaction (
    message_id bigint NOT NULL,
    account_id bigint NOT NULL,
    emoji text NOT NULL,
    CONSTRAINT discussion_reaction_emoji_check CHECK (((length(emoji) >= 1) AND (length(emoji) <= 8)))
);


--
-- Name: episode; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.episode (
    film_id bigint NOT NULL,
    season_number smallint NOT NULL,
    episode_number smallint NOT NULL,
    title text NOT NULL,
    duration_min smallint,
    release_date date,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT episode_duration_min_check CHECK (((duration_min >= 1) AND (duration_min <= 600))),
    CONSTRAINT episode_episode_number_check CHECK (((episode_number >= 1) AND (episode_number <= 1000))),
    CONSTRAINT episode_release_date_check CHECK (((release_date >= '1888-01-01'::date) AND (release_date <= '2200-01-01'::date))),
    CONSTRAINT episode_title_check CHECK (((length(title) >= 1) AND (length(title) <= 255)))
);


--
-- Name: TABLE episode; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.episode IS 'Серия сезона. Здесь хранится настоящая длительность серии.';


--
-- Name: event_type; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.event_type (
    id bigint NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT event_type_code_check CHECK ((code ~ '^[a-z_]{3,48}$'::text)),
    CONSTRAINT event_type_title_check CHECK (((length(title) >= 2) AND (length(title) <= 128)))
);


--
-- Name: TABLE event_type; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.event_type IS 'Справочник типов событий: просмотр страницы, клик, поиск, добавление в папку.';


--
-- Name: event_type_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.event_type ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.event_type_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: file; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.file (
    id bigint NOT NULL,
    storage_key text,
    external_url text,
    mime_type text NOT NULL,
    size_bytes bigint,
    created_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    source_url text,
    source_credit text,
    storage_bucket text,
    storage_endpoint text,
    CONSTRAINT file_external_url_check CHECK (((external_url ~ '^[a-z][a-z0-9+.-]*://'::text) AND (length(external_url) <= 1024))),
    CONSTRAINT file_location_check CHECK ((num_nonnulls(storage_key, external_url) = 1)),
    CONSTRAINT file_mime_type_check CHECK ((mime_type ~ '^[a-z]+/[a-z0-9.+-]{2,64}$'::text)),
    CONSTRAINT file_size_bytes_check CHECK ((size_bytes > 0)),
    CONSTRAINT file_size_known_check CHECK (((storage_key IS NULL) OR (size_bytes IS NOT NULL))),
    CONSTRAINT file_storage_key_check CHECK (((length(storage_key) >= 1) AND (length(storage_key) <= 512)))
);


--
-- Name: TABLE file; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.file IS 'Файл продукта: ключ объекта в S3/MinIO либо ссылка на внешний сервис, плюс служебные поля.';


--
-- Name: COLUMN file.created_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.file.created_by IS 'Кто загрузил файл. NULL, если учётная запись загрузившего удалена.';


--
-- Name: file_cleanup_queue; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.file_cleanup_queue (
    file_id bigint NOT NULL,
    queued_at timestamp with time zone DEFAULT now() NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    attempts integer DEFAULT 0 NOT NULL
);


--
-- Name: file_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.file ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.file_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film (
    id bigint NOT NULL,
    title text NOT NULL,
    original_title text,
    film_type text NOT NULL,
    production_year smallint NOT NULL,
    duration_min smallint,
    age_limit smallint NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    world_premiere_date date,
    russia_premiere_date date,
    release_revision bigint DEFAULT 0 NOT NULL,
    tmdb_id bigint,
    CONSTRAINT film_age_limit_check CHECK ((age_limit = ANY (ARRAY[0, 6, 12, 16, 18]))),
    CONSTRAINT film_description_check CHECK ((length(description) <= 10000)),
    CONSTRAINT film_duration_min_check CHECK (((duration_min >= 1) AND (duration_min <= 6000))),
    CONSTRAINT film_duration_series_check CHECK (((film_type <> 'series'::text) OR (duration_min IS NULL))),
    CONSTRAINT film_film_type_check CHECK ((film_type = ANY (ARRAY['movie'::text, 'series'::text]))),
    CONSTRAINT film_original_title_check CHECK (((length(original_title) >= 1) AND (length(original_title) <= 255))),
    CONSTRAINT film_production_year_check CHECK (((production_year >= 1888) AND (production_year <= 2200))),
    CONSTRAINT film_release_revision_check CHECK ((release_revision >= 0)),
    CONSTRAINT film_russia_premiere_date_check CHECK (((russia_premiere_date >= '1888-01-01'::date) AND (russia_premiere_date <= '2200-01-01'::date))),
    CONSTRAINT film_title_check CHECK (((length(title) >= 1) AND (length(title) <= 255))),
    CONSTRAINT film_tmdb_id_check CHECK ((tmdb_id > 0)),
    CONSTRAINT film_world_premiere_date_check CHECK (((world_premiere_date >= '1888-01-01'::date) AND (world_premiere_date <= '2200-01-01'::date)))
);


--
-- Name: TABLE film; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film IS 'Карточка фильма или сериала. Тип задаётся полем film_type.';


--
-- Name: COLUMN film.production_year; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.film.production_year IS 'Год производства, а не дата премьеры: премьеры лежат в film_release.';


--
-- Name: COLUMN film.duration_min; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.film.duration_min IS 'Только для фильма. У сериала длительность хранится в episode.';


--
-- Name: film_country; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_country (
    film_id bigint NOT NULL,
    country_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: TABLE film_country; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_country IS 'Страны производства фильма, многие ко многим.';


--
-- Name: film_discussion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_discussion (
    id bigint NOT NULL,
    film_id bigint NOT NULL,
    is_closed boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    topic text DEFAULT 'Общее обсуждение'::text NOT NULL,
    CONSTRAINT film_discussion_topic_check CHECK (((length(btrim(topic)) >= 1) AND (length(btrim(topic)) <= 120)))
);


--
-- Name: TABLE film_discussion; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_discussion IS 'Тема обсуждения фильма';


--
-- Name: film_discussion_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.film_discussion ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.film_discussion_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film_file; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_file (
    film_id bigint NOT NULL,
    file_id bigint NOT NULL,
    file_role text NOT NULL,
    sort_order smallint DEFAULT 1 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT film_file_file_role_check CHECK ((file_role = ANY (ARRAY['poster'::text, 'backdrop'::text, 'still'::text, 'trailer'::text]))),
    CONSTRAINT film_file_sort_order_check CHECK ((sort_order > 0))
);


--
-- Name: TABLE film_file; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_file IS 'Файлы фильма: постеры, кадры, трейлеры. Роль и порядок показа задаются здесь.';


--
-- Name: film_genre; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_genre (
    film_id bigint NOT NULL,
    genre_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: TABLE film_genre; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_genre IS 'Связь фильма и жанра, многие ко многим.';


--
-- Name: film_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.film ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.film_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film_location; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_location (
    id bigint NOT NULL,
    film_id bigint NOT NULL,
    name text NOT NULL,
    kind text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    address text,
    latitude double precision,
    longitude double precision,
    sort_order integer DEFAULT 0 NOT NULL,
    published boolean DEFAULT false NOT NULL,
    category text DEFAULT ''::text NOT NULL,
    visitable boolean DEFAULT false NOT NULL,
    country text DEFAULT ''::text NOT NULL,
    CONSTRAINT film_location_category_check CHECK ((category = ANY (ARRAY[''::text, 'building'::text, 'nature'::text, 'street'::text, 'set'::text]))),
    CONSTRAINT film_location_coordinates_check CHECK ((((latitude IS NULL) AND (longitude IS NULL)) OR ((latitude IS NOT NULL) AND (longitude IS NOT NULL) AND ((latitude >= ('-90'::integer)::double precision) AND (latitude <= (90)::double precision)) AND ((longitude >= ('-180'::integer)::double precision) AND (longitude <= (180)::double precision))))),
    CONSTRAINT film_location_country_check CHECK ((char_length(country) <= 100)),
    CONSTRAINT film_location_kind_check CHECK ((kind = ANY (ARRAY['filming'::text, 'story'::text, 'both'::text]))),
    CONSTRAINT film_location_name_check CHECK ((length(btrim(name)) > 0)),
    CONSTRAINT film_location_sort_order_check CHECK ((sort_order >= 0))
);


--
-- Name: film_location_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.film_location ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.film_location_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film_location_photo; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_location_photo (
    film_location_id bigint NOT NULL,
    sort_order integer NOT NULL,
    photo_url text NOT NULL,
    CONSTRAINT film_location_photo_photo_url_check CHECK ((length(btrim(photo_url)) > 0)),
    CONSTRAINT film_location_photo_sort_order_check CHECK ((sort_order >= 0))
);


--
-- Name: film_person; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_person (
    id bigint NOT NULL,
    film_id bigint NOT NULL,
    person_id bigint NOT NULL,
    role_type_id bigint NOT NULL,
    character_name text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT film_person_character_name_check CHECK (((length(character_name) >= 1) AND (length(character_name) <= 255)))
);


--
-- Name: TABLE film_person; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_person IS 'Участие персоны в фильме. character_name заполняется только у актёров.';


--
-- Name: film_person_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.film_person ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.film_person_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film_rating; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_rating (
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    score smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT film_rating_score_check CHECK (((score >= 1) AND (score <= 10)))
);


--
-- Name: TABLE film_rating; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_rating IS 'Оценка фильма пользователем от 1 до 10, одна на пару пользователь-фильм.';


--
-- Name: film_rating_daily; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_rating_daily (
    film_id bigint NOT NULL,
    stat_date date NOT NULL,
    rating_count integer NOT NULL,
    rating_sum integer NOT NULL,
    average_score numeric(4,2) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT film_rating_daily_average_score_check CHECK (((average_score >= (1)::numeric) AND (average_score <= (10)::numeric))),
    CONSTRAINT film_rating_daily_rating_count_check CHECK ((rating_count > 0)),
    CONSTRAINT film_rating_daily_rating_sum_check CHECK ((rating_sum > 0)),
    CONSTRAINT film_rating_daily_stat_date_check CHECK ((stat_date >= '1888-01-01'::date))
);


--
-- Name: TABLE film_rating_daily; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_rating_daily IS 'Снимок рейтинга фильма на конец дня: по нему строится график изменения оценки во времени.';


--
-- Name: COLUMN film_rating_daily.average_score; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.film_rating_daily.average_score IS 'Среднее на дату снимка. Это не дублирование: текущее среднее считается по film_rating, а здесь хранится история.';


--
-- Name: film_rating_history; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_rating_history (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    old_score smallint,
    new_score smallint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT film_rating_history_change_check CHECK (((old_score IS NULL) OR (old_score <> new_score))),
    CONSTRAINT film_rating_history_new_score_check CHECK (((new_score >= 1) AND (new_score <= 10))),
    CONSTRAINT film_rating_history_old_score_check CHECK (((old_score >= 1) AND (old_score <= 10)))
);


--
-- Name: TABLE film_rating_history; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_rating_history IS 'История изменения оценок: было 7, стало 9 (историчность данных).';


--
-- Name: COLUMN film_rating_history.old_score; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.film_rating_history.old_score IS 'Пусто, если это первая оценка пользователя по данному фильму.';


--
-- Name: film_rating_history_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.film_rating_history ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.film_rating_history_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film_release_archive; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_release_archive (
    film_id bigint CONSTRAINT film_release_film_id_not_null NOT NULL,
    country_id bigint CONSTRAINT film_release_country_id_not_null NOT NULL,
    release_type text CONSTRAINT film_release_release_type_not_null NOT NULL,
    release_date date CONSTRAINT film_release_release_date_not_null NOT NULL,
    created_at timestamp with time zone DEFAULT now() CONSTRAINT film_release_created_at_not_null NOT NULL,
    updated_at timestamp with time zone DEFAULT now() CONSTRAINT film_release_updated_at_not_null NOT NULL,
    in_last_snapshot boolean DEFAULT true NOT NULL,
    CONSTRAINT film_release_release_date_check CHECK (((release_date >= '1888-01-01'::date) AND (release_date <= '2200-01-01'::date))),
    CONSTRAINT film_release_release_type_check CHECK ((release_type = ANY (ARRAY['world_premiere'::text, 'cinema'::text, 'digital'::text, 'tv'::text])))
);


--
-- Name: film_revision; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_revision (
    id bigint NOT NULL,
    film_id bigint NOT NULL,
    changed_by bigint,
    title text NOT NULL,
    original_title text,
    film_type text NOT NULL,
    production_year smallint NOT NULL,
    duration_min smallint,
    age_limit smallint NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT film_revision_age_limit_check CHECK ((age_limit = ANY (ARRAY[0, 6, 12, 16, 18]))),
    CONSTRAINT film_revision_film_type_check CHECK ((film_type = ANY (ARRAY['movie'::text, 'series'::text]))),
    CONSTRAINT film_revision_production_year_check CHECK (((production_year >= 1888) AND (production_year <= 2200))),
    CONSTRAINT film_revision_title_check CHECK (((length(title) >= 1) AND (length(title) <= 255)))
);


--
-- Name: TABLE film_revision; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_revision IS 'Предыдущие версии карточки фильма. Пишется триггером при изменении film.';


--
-- Name: COLUMN film_revision.changed_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.film_revision.changed_by IS 'Кто правил карточку. Берётся из параметра сессии app.account_id, который выставляет приложение.';


--
-- Name: film_revision_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.film_revision ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.film_revision_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: film_similar_ranking; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_similar_ranking (
    film_id bigint NOT NULL,
    similar_film_id bigint NOT NULL,
    "position" smallint NOT NULL,
    score numeric NOT NULL,
    CONSTRAINT film_similar_ranking_check CHECK ((film_id <> similar_film_id)),
    CONSTRAINT film_similar_ranking_position_check CHECK ((("position" >= 1) AND ("position" <= 10))),
    CONSTRAINT film_similar_ranking_score_check CHECK (((score > (0)::numeric) AND (score <= (1)::numeric)))
);


--
-- Name: film_tmdb_keyword; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_tmdb_keyword (
    film_id bigint NOT NULL,
    keyword_id bigint NOT NULL
);


--
-- Name: folder; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.folder (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    title text NOT NULL,
    folder_type text NOT NULL,
    is_private boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folder_folder_type_check CHECK ((folder_type = ANY (ARRAY['favorite'::text, 'watch_later'::text, 'watched'::text, 'person'::text, 'custom'::text]))),
    CONSTRAINT folder_title_check CHECK (((length(title) >= 1) AND (length(title) <= 64)))
);


--
-- Name: TABLE folder; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.folder IS 'Папка пользователя: Избранное, Буду смотреть, Просмотренные, папка с персонами, свои папки.';


--
-- Name: folder_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.folder ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.folder_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: folder_item; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.folder_item (
    id bigint NOT NULL,
    folder_id bigint NOT NULL,
    film_id bigint,
    person_id bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT folder_item_target_check CHECK ((num_nonnulls(film_id, person_id) = 1))
);


--
-- Name: TABLE folder_item; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.folder_item IS 'Элемент папки: фильм или персона. Обе ссылки — настоящие внешние ключи, выбор между ними задаёт CHECK.';


--
-- Name: folder_item_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.folder_item ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.folder_item_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: genre; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.genre (
    id bigint NOT NULL,
    name text NOT NULL,
    slug text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT genre_name_check CHECK (((length(name) >= 2) AND (length(name) <= 64))),
    CONSTRAINT genre_slug_check CHECK ((slug ~ '^[a-z0-9-]{2,64}$'::text))
);


--
-- Name: TABLE genre; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.genre IS 'Справочник жанров.';


--
-- Name: genre_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.genre ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.genre_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: moderation_task; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.moderation_task (
    id bigint NOT NULL,
    review_id bigint,
    message_id bigint,
    status text DEFAULT 'pending'::text NOT NULL,
    source text DEFAULT 'auto'::text NOT NULL,
    model_name text,
    model_score numeric(4,3),
    decided_by bigint,
    reason text,
    decided_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT moderation_task_auto_check CHECK (((source <> 'auto'::text) OR ((model_name IS NOT NULL) AND (decided_by IS NULL)))),
    CONSTRAINT moderation_task_decided_at_check CHECK (((status = 'pending'::text) = (decided_at IS NULL))),
    CONSTRAINT moderation_task_manual_check CHECK (((source <> 'manual'::text) OR (status = 'pending'::text) OR (decided_by IS NOT NULL))),
    CONSTRAINT moderation_task_model_name_check CHECK (((length(model_name) >= 2) AND (length(model_name) <= 64))),
    CONSTRAINT moderation_task_model_score_check CHECK (((model_score >= (0)::numeric) AND (model_score <= (1)::numeric))),
    CONSTRAINT moderation_task_reason_check CHECK (((length(reason) >= 3) AND (length(reason) <= 1000))),
    CONSTRAINT moderation_task_source_check CHECK ((source = ANY (ARRAY['auto'::text, 'manual'::text]))),
    CONSTRAINT moderation_task_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'approved'::text, 'rejected'::text]))),
    CONSTRAINT moderation_task_target_check CHECK ((num_nonnulls(review_id, message_id) = 1))
);


--
-- Name: TABLE moderation_task; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.moderation_task IS 'Проверка рецензии или сообщения: автоматическая (нейросеть) или ручная. Публикуется то, что получило approved.';


--
-- Name: COLUMN moderation_task.model_score; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.moderation_task.model_score IS 'Уверенность модели от 0 до 1. По ней настраивается порог отправки на ручную проверку.';


--
-- Name: moderation_task_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.moderation_task ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.moderation_task_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: notification; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    message text NOT NULL,
    is_read boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    film_id bigint,
    notification_type text,
    release_revision bigint,
    remind_before_days smallint,
    superseded_at timestamp with time zone,
    first_shown_at timestamp with time zone,
    expires_at timestamp with time zone,
    dismissed_at timestamp with time zone,
    CONSTRAINT notification_display_lifetime_check CHECK ((((first_shown_at IS NULL) AND (expires_at IS NULL)) OR ((first_shown_at IS NOT NULL) AND (expires_at IS NOT NULL) AND (expires_at = (first_shown_at + '10:00:00'::interval))))),
    CONSTRAINT notification_message_check CHECK (((length(message) >= 1) AND (length(message) <= 1000))),
    CONSTRAINT notification_release_revision_check CHECK ((release_revision >= 0)),
    CONSTRAINT notification_reminder_days_check CHECK (((remind_before_days >= 0) AND (remind_before_days <= 30))),
    CONSTRAINT notification_reminder_identity_check CHECK ((((release_revision IS NULL) AND (remind_before_days IS NULL)) OR ((release_revision IS NOT NULL) AND (remind_before_days IS NOT NULL))))
);


--
-- Name: TABLE notification; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.notification IS 'Уведомление пользователю, доставляется по вебсокету. Личные данные, удаляются вместе с аккаунтом.';


--
-- Name: notification_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.notification ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.notification_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: notification_push_outbox; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_push_outbox (
    id bigint NOT NULL,
    notification_id bigint NOT NULL,
    subscription_id bigint NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    locked_until timestamp with time zone,
    lease_token uuid,
    delivered_at timestamp with time zone,
    cancelled_at timestamp with time zone,
    last_status integer,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT notification_push_outbox_attempts_check CHECK ((attempts >= 0))
);


--
-- Name: notification_push_outbox_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.notification_push_outbox ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.notification_push_outbox_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: object_deletion_queue; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.object_deletion_queue (
    id bigint NOT NULL,
    bucket text,
    storage_key text NOT NULL,
    queued_at timestamp with time zone DEFAULT now() NOT NULL,
    next_attempt_at timestamp with time zone DEFAULT now() NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    storage_endpoint text
);


--
-- Name: object_deletion_queue_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.object_deletion_queue ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.object_deletion_queue_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: page; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.page (
    id bigint NOT NULL,
    path text NOT NULL,
    title text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT page_path_check CHECK (((path ~ '^/'::text) AND (length(path) <= 512))),
    CONSTRAINT page_title_check CHECK (((length(title) >= 1) AND (length(title) <= 255)))
);


--
-- Name: TABLE page; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.page IS 'Страница сайта в виде шаблона пути, например /film/:id. Справочник для событий просмотра.';


--
-- Name: page_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.page ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.page_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: permission; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.permission (
    id bigint NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT permission_code_check CHECK ((code ~ '^[a-z_.]{3,64}$'::text)),
    CONSTRAINT permission_title_check CHECK (((length(title) >= 2) AND (length(title) <= 128)))
);


--
-- Name: TABLE permission; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.permission IS 'Отдельное право: написать рецензию, модерировать контент, править каталог, загрузить файл.';


--
-- Name: permission_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.permission ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.permission_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: person; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.person (
    id bigint NOT NULL,
    first_name text NOT NULL,
    last_name text NOT NULL,
    birth_date date,
    photo_file_id bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    original_name text,
    death_date date,
    birth_place text,
    biography text,
    source_url text,
    CONSTRAINT person_birth_date_check CHECK ((birth_date > '1800-01-01'::date)),
    CONSTRAINT person_first_name_check CHECK (((length(first_name) >= 1) AND (length(first_name) <= 128))),
    CONSTRAINT person_last_name_check CHECK (((length(last_name) >= 1) AND (length(last_name) <= 128)))
);


--
-- Name: TABLE person; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.person IS 'Персона: актёр, режиссёр, сценарист. Роль в конкретном фильме хранится в film_person.';


--
-- Name: person_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.person ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.person_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: push_subscription; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.push_subscription (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    endpoint text NOT NULL,
    p256dh text NOT NULL,
    auth text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT push_subscription_endpoint_check CHECK (((length(endpoint) >= 1) AND (length(endpoint) <= 2048)))
);


--
-- Name: push_subscription_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.push_subscription ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.push_subscription_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: recommendation_keyword_exclusion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.recommendation_keyword_exclusion (
    keyword_name text NOT NULL,
    CONSTRAINT recommendation_keyword_exclusion_keyword_name_check CHECK (((keyword_name <> ''::text) AND (keyword_name = lower(btrim(keyword_name)))))
);


--
-- Name: release_reminder_processing; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.release_reminder_processing (
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    release_revision bigint NOT NULL,
    remind_before_days smallint NOT NULL,
    processed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT release_reminder_processing_days_check CHECK (((remind_before_days >= 0) AND (remind_before_days <= 30))),
    CONSTRAINT release_reminder_processing_revision_check CHECK ((release_revision >= 0))
);


--
-- Name: release_subscription; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.release_subscription (
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: TABLE release_subscription; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.release_subscription IS 'Подписка на выход фильма: "Напомнить о выходе".';


--
-- Name: release_subscription_reminder; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.release_subscription_reminder (
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    remind_before_days smallint NOT NULL,
    CONSTRAINT release_subscription_reminder_remind_before_days_check CHECK (((remind_before_days >= 0) AND (remind_before_days <= 30)))
);


--
-- Name: TABLE release_subscription_reminder; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.release_subscription_reminder IS 'Напоминания о выходе фильмов.';


--
-- Name: review; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.review (
    id bigint NOT NULL,
    account_id bigint NOT NULL,
    film_id bigint NOT NULL,
    title text NOT NULL,
    content text NOT NULL,
    contains_spoilers boolean DEFAULT false NOT NULL,
    deleted_at timestamp with time zone,
    deleted_by bigint,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    version integer DEFAULT 1 NOT NULL,
    CONSTRAINT review_content_check CHECK (((length(content) >= 50) AND (length(content) <= 20000))),
    CONSTRAINT review_deleted_pair_check CHECK (((deleted_at IS NULL) = (deleted_by IS NULL))),
    CONSTRAINT review_title_check CHECK (((length(title) >= 3) AND (length(title) <= 255))),
    CONSTRAINT review_version_check CHECK ((version > 0))
);


--
-- Name: TABLE review; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.review IS 'Рецензия пользователя на фильм. Одна действующая рецензия на пару пользователь-фильм; после удаления можно написать новую.';


--
-- Name: COLUMN review.deleted_by; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.review.deleted_by IS 'Кто удалил рецензию: если совпадает с account_id — сам автор, иначе модератор.';


--
-- Name: COLUMN review.version; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.review.version IS 'Номер версии строки для оптимистической блокировки: клиент присылает версию, которую читал, и UPDATE проходит только если она совпала.';


--
-- Name: review_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.review ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.review_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: review_revision; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.review_revision (
    id bigint NOT NULL,
    review_id bigint NOT NULL,
    title text NOT NULL,
    content text NOT NULL,
    contains_spoilers boolean NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT review_revision_content_check CHECK (((length(content) >= 50) AND (length(content) <= 20000))),
    CONSTRAINT review_revision_title_check CHECK (((length(title) >= 3) AND (length(title) <= 255)))
);


--
-- Name: TABLE review_revision; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.review_revision IS 'Предыдущие версии рецензии. Пишется триггером при изменении текста.';


--
-- Name: review_revision_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.review_revision ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.review_revision_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: role; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.role (
    id bigint NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT role_code_check CHECK ((code ~ '^[a-z_]{3,32}$'::text)),
    CONSTRAINT role_title_check CHECK (((length(title) >= 2) AND (length(title) <= 64)))
);


--
-- Name: TABLE role; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.role IS 'Роль пользователя: читатель, модератор, редактор, администратор.';


--
-- Name: role_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.role ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.role_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: role_permission; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.role_permission (
    role_id bigint NOT NULL,
    permission_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: TABLE role_permission; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.role_permission IS 'Какие права даёт роль. Набор прав настраивается данными, а не кодом приложения.';


--
-- Name: role_type; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.role_type (
    id bigint NOT NULL,
    code text NOT NULL,
    title text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT role_type_code_check CHECK ((code ~ '^[a-z_]{3,32}$'::text)),
    CONSTRAINT role_type_title_check CHECK (((length(title) >= 2) AND (length(title) <= 64)))
);


--
-- Name: TABLE role_type; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.role_type IS 'Справочник кинопрофессий: актёр, режиссёр, сценарист, продюсер, композитор, оператор.';


--
-- Name: role_type_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.role_type ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.role_type_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: search_query; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.search_query (
    id bigint NOT NULL,
    visit_id bigint NOT NULL,
    query_text text NOT NULL,
    result_count integer NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT search_query_query_text_check CHECK (((length(query_text) >= 1) AND (length(query_text) <= 255))),
    CONSTRAINT search_query_result_count_check CHECK ((result_count >= 0))
);


--
-- Name: TABLE search_query; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.search_query IS 'Поисковые запросы: текст запроса и число найденных результатов. Запросы без результатов показывают, чего не хватает в каталоге.';


--
-- Name: search_query_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.search_query ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.search_query_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: season; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.season (
    film_id bigint NOT NULL,
    film_type text DEFAULT 'series'::text NOT NULL,
    season_number smallint NOT NULL,
    title text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT season_film_type_check CHECK ((film_type = 'series'::text)),
    CONSTRAINT season_season_number_check CHECK (((season_number >= 0) AND (season_number <= 100))),
    CONSTRAINT season_title_check CHECK (((length(title) >= 1) AND (length(title) <= 255)))
);


--
-- Name: TABLE season; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.season IS 'Сезон сериала. Правило "сезоны только у сериала" держит составной внешний ключ на (id, film_type).';


--
-- Name: COLUMN season.film_type; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.season.film_type IS 'Всегда series. Поле существует только ради составного внешнего ключа на film.';


--
-- Name: similar_film; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.similar_film (
    film_id bigint NOT NULL,
    similar_film_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT similar_film_order_check CHECK ((film_id < similar_film_id))
);


--
-- Name: TABLE similar_film; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.similar_film IS 'Похожие фильмы. Одна строка на пару, симметричность обеспечена CHECK film_id < similar_film_id.';


--
-- Name: tmdb_keyword; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tmdb_keyword (
    id bigint NOT NULL,
    name text NOT NULL,
    CONSTRAINT tmdb_keyword_id_check CHECK ((id > 0)),
    CONSTRAINT tmdb_keyword_name_check CHECK ((length(btrim(name)) > 0))
);


--
-- Name: traffic_source; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.traffic_source (
    id bigint NOT NULL,
    utm_source text NOT NULL,
    utm_medium text,
    utm_campaign text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT traffic_source_utm_campaign_check CHECK (((length(utm_campaign) >= 1) AND (length(utm_campaign) <= 128))),
    CONSTRAINT traffic_source_utm_medium_check CHECK (((length(utm_medium) >= 1) AND (length(utm_medium) <= 128))),
    CONSTRAINT traffic_source_utm_source_check CHECK (((length(utm_source) >= 1) AND (length(utm_source) <= 128)))
);


--
-- Name: TABLE traffic_source; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.traffic_source IS 'Рекламный источник перехода: пара utm-меток. Справочник, чтобы не повторять метки в каждом визите.';


--
-- Name: traffic_source_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.traffic_source ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.traffic_source_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: visit; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.visit (
    id bigint NOT NULL,
    visitor_id bigint NOT NULL,
    account_id bigint,
    traffic_source_id bigint,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    finished_at timestamp with time zone,
    user_agent text,
    ip_address inet,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT visit_finished_at_check CHECK ((finished_at >= started_at)),
    CONSTRAINT visit_user_agent_check CHECK (((length(user_agent) >= 1) AND (length(user_agent) <= 512)))
);


--
-- Name: TABLE visit; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.visit IS 'Визит на сайт: цепочка событий одного посетителя. Пустой account_id означает, что пользователь не вошёл.';


--
-- Name: visit_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.visit ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.visit_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: visitor; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.visitor (
    id bigint NOT NULL,
    public_id text NOT NULL,
    first_seen_at timestamp with time zone DEFAULT now() NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT visitor_public_id_check CHECK ((public_id ~ '^[A-Za-z0-9_-]{16,64}$'::text))
);


--
-- Name: TABLE visitor; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.visitor IS 'Анонимный посетитель сайта. Идентификатор хранится в браузере и связывает события до и после входа в аккаунт.';


--
-- Name: visitor_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.visitor ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.visitor_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: account_ban account_ban_no_overlap; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_ban
    ADD CONSTRAINT account_ban_no_overlap EXCLUDE USING gist (account_id WITH =, active_during WITH &&);


--
-- Name: account_ban account_ban_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_ban
    ADD CONSTRAINT account_ban_pkey PRIMARY KEY (id);


--
-- Name: account account_email_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account
    ADD CONSTRAINT account_email_key UNIQUE (email);


--
-- Name: account account_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account
    ADD CONSTRAINT account_pkey PRIMARY KEY (id);


--
-- Name: account_role_history account_role_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_role_history
    ADD CONSTRAINT account_role_history_pkey PRIMARY KEY (id);


--
-- Name: account account_username_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account
    ADD CONSTRAINT account_username_key UNIQUE (username);


--
-- Name: analytic_event analytic_event_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_pkey PRIMARY KEY (id);


--
-- Name: calendar_schema_migrations calendar_schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.calendar_schema_migrations
    ADD CONSTRAINT calendar_schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: collection_film collection_film_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection_film
    ADD CONSTRAINT collection_film_pkey PRIMARY KEY (collection_id, film_id);


--
-- Name: collection_film collection_film_position_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection_film
    ADD CONSTRAINT collection_film_position_key UNIQUE (collection_id, "position") DEFERRABLE;


--
-- Name: collection collection_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection
    ADD CONSTRAINT collection_pkey PRIMARY KEY (id);


--
-- Name: collection collection_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection
    ADD CONSTRAINT collection_slug_key UNIQUE (slug);


--
-- Name: country country_iso_code_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.country
    ADD CONSTRAINT country_iso_code_key UNIQUE (iso_code);


--
-- Name: country country_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.country
    ADD CONSTRAINT country_name_key UNIQUE (name);


--
-- Name: country country_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.country
    ADD CONSTRAINT country_pkey PRIMARY KEY (id);


--
-- Name: discussion_like discussion_like_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_like
    ADD CONSTRAINT discussion_like_pkey PRIMARY KEY (discussion_id, account_id);


--
-- Name: discussion_message discussion_message_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_message
    ADD CONSTRAINT discussion_message_pkey PRIMARY KEY (id);


--
-- Name: discussion_photo discussion_photo_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_photo
    ADD CONSTRAINT discussion_photo_pkey PRIMARY KEY (message_id, "position");


--
-- Name: discussion_reaction discussion_reaction_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_reaction
    ADD CONSTRAINT discussion_reaction_pkey PRIMARY KEY (message_id, account_id, emoji);


--
-- Name: episode episode_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.episode
    ADD CONSTRAINT episode_pkey PRIMARY KEY (film_id, season_number, episode_number);


--
-- Name: event_type event_type_code_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.event_type
    ADD CONSTRAINT event_type_code_key UNIQUE (code);


--
-- Name: event_type event_type_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.event_type
    ADD CONSTRAINT event_type_pkey PRIMARY KEY (id);


--
-- Name: event_type event_type_title_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.event_type
    ADD CONSTRAINT event_type_title_key UNIQUE (title);


--
-- Name: file_cleanup_queue file_cleanup_queue_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.file_cleanup_queue
    ADD CONSTRAINT file_cleanup_queue_pkey PRIMARY KEY (file_id);


--
-- Name: file file_external_url_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.file
    ADD CONSTRAINT file_external_url_key UNIQUE (external_url);


--
-- Name: file file_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.file
    ADD CONSTRAINT file_pkey PRIMARY KEY (id);


--
-- Name: file file_storage_key_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.file
    ADD CONSTRAINT file_storage_key_key UNIQUE (storage_key);


--
-- Name: film_country film_country_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_country
    ADD CONSTRAINT film_country_pkey PRIMARY KEY (film_id, country_id);


--
-- Name: film_discussion film_discussion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_discussion
    ADD CONSTRAINT film_discussion_pkey PRIMARY KEY (id);


--
-- Name: film_file film_file_order_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_file
    ADD CONSTRAINT film_file_order_key UNIQUE (film_id, file_role, sort_order);


--
-- Name: film_file film_file_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_file
    ADD CONSTRAINT film_file_pkey PRIMARY KEY (film_id, file_id);


--
-- Name: film_genre film_genre_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_genre
    ADD CONSTRAINT film_genre_pkey PRIMARY KEY (film_id, genre_id);


--
-- Name: film film_id_film_type_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film
    ADD CONSTRAINT film_id_film_type_key UNIQUE (id, film_type);


--
-- Name: film_location_photo film_location_photo_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_location_photo
    ADD CONSTRAINT film_location_photo_pkey PRIMARY KEY (film_location_id, sort_order);


--
-- Name: film_location film_location_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_location
    ADD CONSTRAINT film_location_pkey PRIMARY KEY (id);


--
-- Name: film_person film_person_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_person
    ADD CONSTRAINT film_person_pkey PRIMARY KEY (id);


--
-- Name: film_person film_person_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_person
    ADD CONSTRAINT film_person_unique UNIQUE NULLS NOT DISTINCT (film_id, person_id, role_type_id, character_name);


--
-- Name: film film_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film
    ADD CONSTRAINT film_pkey PRIMARY KEY (id);


--
-- Name: film_rating_daily film_rating_daily_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating_daily
    ADD CONSTRAINT film_rating_daily_pkey PRIMARY KEY (film_id, stat_date);


--
-- Name: film_rating_history film_rating_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating_history
    ADD CONSTRAINT film_rating_history_pkey PRIMARY KEY (id);


--
-- Name: film_rating film_rating_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating
    ADD CONSTRAINT film_rating_pkey PRIMARY KEY (account_id, film_id);


--
-- Name: film_release_archive film_release_archive_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_release_archive
    ADD CONSTRAINT film_release_archive_pkey PRIMARY KEY (film_id, country_id, release_type, release_date);


--
-- Name: film_revision film_revision_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_revision
    ADD CONSTRAINT film_revision_pkey PRIMARY KEY (id);


--
-- Name: film_similar_ranking film_similar_ranking_film_id_similar_film_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_similar_ranking
    ADD CONSTRAINT film_similar_ranking_film_id_similar_film_id_key UNIQUE (film_id, similar_film_id);


--
-- Name: film_similar_ranking film_similar_ranking_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_similar_ranking
    ADD CONSTRAINT film_similar_ranking_pkey PRIMARY KEY (film_id, "position");


--
-- Name: film_tmdb_keyword film_tmdb_keyword_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_tmdb_keyword
    ADD CONSTRAINT film_tmdb_keyword_pkey PRIMARY KEY (film_id, keyword_id);


--
-- Name: folder folder_account_id_title_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder
    ADD CONSTRAINT folder_account_id_title_key UNIQUE (account_id, title);


--
-- Name: folder_item folder_item_film_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder_item
    ADD CONSTRAINT folder_item_film_key UNIQUE (folder_id, film_id);


--
-- Name: folder_item folder_item_person_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder_item
    ADD CONSTRAINT folder_item_person_key UNIQUE (folder_id, person_id);


--
-- Name: folder_item folder_item_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder_item
    ADD CONSTRAINT folder_item_pkey PRIMARY KEY (id);


--
-- Name: folder folder_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder
    ADD CONSTRAINT folder_pkey PRIMARY KEY (id);


--
-- Name: genre genre_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.genre
    ADD CONSTRAINT genre_name_key UNIQUE (name);


--
-- Name: genre genre_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.genre
    ADD CONSTRAINT genre_pkey PRIMARY KEY (id);


--
-- Name: genre genre_slug_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.genre
    ADD CONSTRAINT genre_slug_key UNIQUE (slug);


--
-- Name: moderation_task moderation_task_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_task
    ADD CONSTRAINT moderation_task_pkey PRIMARY KEY (id);


--
-- Name: notification notification_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_pkey PRIMARY KEY (id);


--
-- Name: notification_push_outbox notification_push_outbox_notification_id_subscription_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_push_outbox
    ADD CONSTRAINT notification_push_outbox_notification_id_subscription_id_key UNIQUE (notification_id, subscription_id);


--
-- Name: notification_push_outbox notification_push_outbox_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_push_outbox
    ADD CONSTRAINT notification_push_outbox_pkey PRIMARY KEY (id);


--
-- Name: object_deletion_queue object_deletion_queue_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.object_deletion_queue
    ADD CONSTRAINT object_deletion_queue_pkey PRIMARY KEY (id);


--
-- Name: page page_path_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.page
    ADD CONSTRAINT page_path_key UNIQUE (path);


--
-- Name: page page_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.page
    ADD CONSTRAINT page_pkey PRIMARY KEY (id);


--
-- Name: permission permission_code_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permission
    ADD CONSTRAINT permission_code_key UNIQUE (code);


--
-- Name: permission permission_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permission
    ADD CONSTRAINT permission_pkey PRIMARY KEY (id);


--
-- Name: permission permission_title_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permission
    ADD CONSTRAINT permission_title_key UNIQUE (title);


--
-- Name: person person_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.person
    ADD CONSTRAINT person_pkey PRIMARY KEY (id);


--
-- Name: push_subscription push_subscription_endpoint_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.push_subscription
    ADD CONSTRAINT push_subscription_endpoint_key UNIQUE (endpoint);


--
-- Name: push_subscription push_subscription_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.push_subscription
    ADD CONSTRAINT push_subscription_pkey PRIMARY KEY (id);


--
-- Name: recommendation_keyword_exclusion recommendation_keyword_exclusion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_keyword_exclusion
    ADD CONSTRAINT recommendation_keyword_exclusion_pkey PRIMARY KEY (keyword_name);


--
-- Name: release_subscription_reminder release_reminder_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_subscription_reminder
    ADD CONSTRAINT release_reminder_pkey PRIMARY KEY (account_id, film_id, remind_before_days);


--
-- Name: release_reminder_processing release_reminder_processing_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_reminder_processing
    ADD CONSTRAINT release_reminder_processing_pkey PRIMARY KEY (account_id, film_id, release_revision, remind_before_days);


--
-- Name: release_subscription release_subscription_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_subscription
    ADD CONSTRAINT release_subscription_pkey PRIMARY KEY (account_id, film_id);


--
-- Name: review review_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review
    ADD CONSTRAINT review_pkey PRIMARY KEY (id);


--
-- Name: review_revision review_revision_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_revision
    ADD CONSTRAINT review_revision_pkey PRIMARY KEY (id);


--
-- Name: role role_code_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role
    ADD CONSTRAINT role_code_key UNIQUE (code);


--
-- Name: role_permission role_permission_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permission
    ADD CONSTRAINT role_permission_pkey PRIMARY KEY (role_id, permission_id);


--
-- Name: role role_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role
    ADD CONSTRAINT role_pkey PRIMARY KEY (id);


--
-- Name: role role_title_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role
    ADD CONSTRAINT role_title_key UNIQUE (title);


--
-- Name: role_type role_type_code_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_type
    ADD CONSTRAINT role_type_code_key UNIQUE (code);


--
-- Name: role_type role_type_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_type
    ADD CONSTRAINT role_type_pkey PRIMARY KEY (id);


--
-- Name: role_type role_type_title_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_type
    ADD CONSTRAINT role_type_title_key UNIQUE (title);


--
-- Name: search_query search_query_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.search_query
    ADD CONSTRAINT search_query_pkey PRIMARY KEY (id);


--
-- Name: season season_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.season
    ADD CONSTRAINT season_pkey PRIMARY KEY (film_id, season_number);


--
-- Name: similar_film similar_film_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.similar_film
    ADD CONSTRAINT similar_film_pkey PRIMARY KEY (film_id, similar_film_id);


--
-- Name: tmdb_keyword tmdb_keyword_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tmdb_keyword
    ADD CONSTRAINT tmdb_keyword_pkey PRIMARY KEY (id);


--
-- Name: traffic_source traffic_source_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.traffic_source
    ADD CONSTRAINT traffic_source_key UNIQUE NULLS NOT DISTINCT (utm_source, utm_medium, utm_campaign);


--
-- Name: traffic_source traffic_source_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.traffic_source
    ADD CONSTRAINT traffic_source_pkey PRIMARY KEY (id);


--
-- Name: visit visit_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.visit
    ADD CONSTRAINT visit_pkey PRIMARY KEY (id);


--
-- Name: visitor visitor_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.visitor
    ADD CONSTRAINT visitor_pkey PRIMARY KEY (id);


--
-- Name: visitor visitor_public_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.visitor
    ADD CONSTRAINT visitor_public_id_key UNIQUE (public_id);


--
-- Name: account_email_lower_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX account_email_lower_key ON public.account USING btree (lower(email));


--
-- Name: account_username_lower_key; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX account_username_lower_key ON public.account USING btree (lower(username));


--
-- Name: discussion_film_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX discussion_film_idx ON public.film_discussion USING btree (film_id, id);


--
-- Name: discussion_visible_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX discussion_visible_idx ON public.discussion_message USING btree (discussion_id, id) WHERE (deleted_at IS NULL);


--
-- Name: film_location_film_order_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_location_film_order_idx ON public.film_location USING btree (film_id, sort_order, id);


--
-- Name: film_person_search_person_role_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_person_search_person_role_idx ON public.film_person USING btree (person_id, role_type_id);


--
-- Name: film_russia_premiere_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_russia_premiere_idx ON public.film USING btree (russia_premiere_date, id) WHERE (russia_premiere_date IS NOT NULL);


--
-- Name: film_search_original_title_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_search_original_title_idx ON public.film USING gin (lower(original_title) public.gin_trgm_ops);


--
-- Name: film_search_title_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_search_title_idx ON public.film USING gin (lower(title) public.gin_trgm_ops);


--
-- Name: film_similar_ranking_similar_film_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_similar_ranking_similar_film_id_idx ON public.film_similar_ranking USING btree (similar_film_id);


--
-- Name: film_tmdb_keyword_keyword_id_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX film_tmdb_keyword_keyword_id_idx ON public.film_tmdb_keyword USING btree (keyword_id, film_id);


--
-- Name: film_type_tmdb_id_uidx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX film_type_tmdb_id_uidx ON public.film USING btree (film_type, tmdb_id) WHERE (tmdb_id IS NOT NULL);


--
-- Name: folder_system_unique_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX folder_system_unique_idx ON public.folder USING btree (account_id, folder_type) WHERE (folder_type <> 'custom'::text);


--
-- Name: moderation_task_message_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX moderation_task_message_pending_idx ON public.moderation_task USING btree (message_id) WHERE ((status = 'pending'::text) AND (message_id IS NOT NULL));


--
-- Name: moderation_task_review_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX moderation_task_review_pending_idx ON public.moderation_task USING btree (review_id) WHERE ((status = 'pending'::text) AND (review_id IS NOT NULL));


--
-- Name: notification_push_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX notification_push_pending_idx ON public.notification_push_outbox USING btree (next_attempt_at, id) WHERE ((delivered_at IS NULL) AND (cancelled_at IS NULL));


--
-- Name: notification_release_identity_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX notification_release_identity_idx ON public.notification USING btree (account_id, film_id, notification_type, release_revision, remind_before_days) WHERE ((film_id IS NOT NULL) AND (release_revision IS NOT NULL));


--
-- Name: notification_release_once_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX notification_release_once_idx ON public.notification USING btree (account_id, film_id, notification_type) WHERE ((film_id IS NOT NULL) AND (release_revision IS NULL));


--
-- Name: person_search_name_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX person_search_name_idx ON public.person USING gin (lower(((first_name || ' '::text) || last_name)) public.gin_trgm_ops);


--
-- Name: person_search_original_name_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX person_search_original_name_idx ON public.person USING gin (lower(original_name) public.gin_trgm_ops);


--
-- Name: profile_folder_page_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX profile_folder_page_idx ON public.folder_item USING btree (folder_id, created_at DESC, film_id DESC);


--
-- Name: profile_rating_page_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX profile_rating_page_idx ON public.film_rating USING btree (account_id, updated_at DESC, film_id DESC);


--
-- Name: profile_review_page_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX profile_review_page_idx ON public.review USING btree (account_id, created_at DESC, id DESC) WHERE (deleted_at IS NULL);


--
-- Name: push_subscription_account_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX push_subscription_account_idx ON public.push_subscription USING btree (account_id);


--
-- Name: review_active_unique_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX review_active_unique_idx ON public.review USING btree (account_id, film_id) WHERE (deleted_at IS NULL);


--
-- Name: INDEX review_active_unique_idx; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON INDEX public.review_active_unique_idx IS 'Ограничение целостности: у пользователя не бывает двух неудалённых рецензий на один фильм. Удалённые рецензии остаются в таблице и повторной записи не мешают.';


--
-- Name: account_ban account_ban_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER account_ban_set_updated_at BEFORE UPDATE ON public.account_ban FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: account account_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER account_set_updated_at BEFORE UPDATE ON public.account FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: account account_write_role_history; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER account_write_role_history AFTER INSERT OR UPDATE OF role_id ON public.account FOR EACH ROW EXECUTE FUNCTION public.write_account_role_history();


--
-- Name: film_rating check_rating_premiere; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER check_rating_premiere BEFORE INSERT OR UPDATE OF score, film_id ON public.film_rating FOR EACH ROW EXECUTE FUNCTION public.require_film_premiere();


--
-- Name: review check_review_premiere; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER check_review_premiere BEFORE INSERT OR UPDATE OF title, content, contains_spoilers, film_id ON public.review FOR EACH ROW EXECUTE FUNCTION public.require_film_premiere();


--
-- Name: folder_item check_watched_premiere; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER check_watched_premiere BEFORE INSERT OR UPDATE OF folder_id, film_id ON public.folder_item FOR EACH ROW EXECUTE FUNCTION public.require_film_premiere();


--
-- Name: account cleanup_avatar_file_id; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER cleanup_avatar_file_id AFTER DELETE OR UPDATE OF avatar_file_id ON public.account FOR EACH ROW EXECUTE FUNCTION public.enqueue_detached_file('avatar_file_id');


--
-- Name: collection cleanup_cover_file_id; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER cleanup_cover_file_id AFTER DELETE OR UPDATE OF cover_file_id ON public.collection FOR EACH ROW EXECUTE FUNCTION public.enqueue_detached_file('cover_file_id');


--
-- Name: file cleanup_deleted_object; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER cleanup_deleted_object AFTER DELETE ON public.file FOR EACH ROW EXECUTE FUNCTION public.enqueue_deleted_object();


--
-- Name: film_file cleanup_file_id; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER cleanup_file_id AFTER DELETE OR UPDATE OF file_id ON public.film_file FOR EACH ROW EXECUTE FUNCTION public.enqueue_detached_file('file_id');


--
-- Name: person cleanup_photo_file_id; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER cleanup_photo_file_id AFTER DELETE OR UPDATE OF photo_file_id ON public.person FOR EACH ROW EXECUTE FUNCTION public.enqueue_detached_file('photo_file_id');


--
-- Name: collection collection_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER collection_set_updated_at BEFORE UPDATE ON public.collection FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: country country_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER country_set_updated_at BEFORE UPDATE ON public.country FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: discussion_message discussion_message_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER discussion_message_set_updated_at BEFORE UPDATE ON public.discussion_message FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: episode episode_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER episode_set_updated_at BEFORE UPDATE ON public.episode FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: event_type event_type_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER event_type_set_updated_at BEFORE UPDATE ON public.event_type FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: file file_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER file_set_updated_at BEFORE UPDATE ON public.file FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: film_discussion film_discussion_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_discussion_set_updated_at BEFORE UPDATE ON public.film_discussion FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: film_person film_person_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_person_set_updated_at BEFORE UPDATE ON public.film_person FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: film_rating film_rating_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_rating_set_updated_at BEFORE UPDATE ON public.film_rating FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: film_rating film_rating_write_history; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_rating_write_history AFTER INSERT OR UPDATE ON public.film_rating FOR EACH ROW EXECUTE FUNCTION public.write_film_rating_history();


--
-- Name: film film_release_revision; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_release_revision BEFORE UPDATE OF world_premiere_date, russia_premiere_date ON public.film FOR EACH ROW EXECUTE FUNCTION public.bump_film_release_revision();


--
-- Name: film film_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_set_updated_at BEFORE UPDATE ON public.film FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: film film_write_revision; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_write_revision BEFORE UPDATE ON public.film FOR EACH ROW EXECUTE FUNCTION public.write_film_revision();


--
-- Name: folder folder_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER folder_set_updated_at BEFORE UPDATE ON public.folder FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: genre genre_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER genre_set_updated_at BEFORE UPDATE ON public.genre FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: moderation_task moderation_task_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER moderation_task_set_updated_at BEFORE UPDATE ON public.moderation_task FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: notification notification_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER notification_set_updated_at BEFORE UPDATE ON public.notification FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: page page_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER page_set_updated_at BEFORE UPDATE ON public.page FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: permission permission_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER permission_set_updated_at BEFORE UPDATE ON public.permission FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: person person_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER person_set_updated_at BEFORE UPDATE ON public.person FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: review review_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER review_set_updated_at BEFORE UPDATE ON public.review FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: review review_write_revision; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER review_write_revision BEFORE UPDATE ON public.review FOR EACH ROW EXECUTE FUNCTION public.write_review_revision();


--
-- Name: role role_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER role_set_updated_at BEFORE UPDATE ON public.role FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: role_type role_type_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER role_type_set_updated_at BEFORE UPDATE ON public.role_type FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: season season_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER season_set_updated_at BEFORE UPDATE ON public.season FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: traffic_source traffic_source_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER traffic_source_set_updated_at BEFORE UPDATE ON public.traffic_source FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: visit visit_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER visit_set_updated_at BEFORE UPDATE ON public.visit FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: visitor visitor_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER visitor_set_updated_at BEFORE UPDATE ON public.visitor FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: account account_avatar_file_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account
    ADD CONSTRAINT account_avatar_file_id_fkey FOREIGN KEY (avatar_file_id) REFERENCES public.file(id) ON DELETE SET NULL;


--
-- Name: account_ban account_ban_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_ban
    ADD CONSTRAINT account_ban_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: account_ban account_ban_moderator_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_ban
    ADD CONSTRAINT account_ban_moderator_id_fkey FOREIGN KEY (moderator_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: account_role_history account_role_history_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_role_history
    ADD CONSTRAINT account_role_history_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: account_role_history account_role_history_changed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_role_history
    ADD CONSTRAINT account_role_history_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: account_role_history account_role_history_new_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_role_history
    ADD CONSTRAINT account_role_history_new_role_id_fkey FOREIGN KEY (new_role_id) REFERENCES public.role(id) ON DELETE RESTRICT;


--
-- Name: account_role_history account_role_history_old_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_role_history
    ADD CONSTRAINT account_role_history_old_role_id_fkey FOREIGN KEY (old_role_id) REFERENCES public.role(id) ON DELETE RESTRICT;


--
-- Name: account account_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account
    ADD CONSTRAINT account_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.role(id) ON DELETE RESTRICT;


--
-- Name: analytic_event analytic_event_collection_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_collection_id_fkey FOREIGN KEY (collection_id) REFERENCES public.collection(id) ON DELETE CASCADE;


--
-- Name: analytic_event analytic_event_event_type_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_event_type_id_fkey FOREIGN KEY (event_type_id) REFERENCES public.event_type(id) ON DELETE RESTRICT;


--
-- Name: analytic_event analytic_event_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: analytic_event analytic_event_page_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_page_id_fkey FOREIGN KEY (page_id) REFERENCES public.page(id) ON DELETE RESTRICT;


--
-- Name: analytic_event analytic_event_person_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_person_id_fkey FOREIGN KEY (person_id) REFERENCES public.person(id) ON DELETE CASCADE;


--
-- Name: analytic_event analytic_event_visit_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_visit_id_fkey FOREIGN KEY (visit_id) REFERENCES public.visit(id) ON DELETE CASCADE;


--
-- Name: collection collection_cover_file_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection
    ADD CONSTRAINT collection_cover_file_id_fkey FOREIGN KEY (cover_file_id) REFERENCES public.file(id) ON DELETE SET NULL;


--
-- Name: collection_film collection_film_collection_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection_film
    ADD CONSTRAINT collection_film_collection_id_fkey FOREIGN KEY (collection_id) REFERENCES public.collection(id) ON DELETE CASCADE;


--
-- Name: collection_film collection_film_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.collection_film
    ADD CONSTRAINT collection_film_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: discussion_like discussion_like_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_like
    ADD CONSTRAINT discussion_like_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: discussion_like discussion_like_discussion_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_like
    ADD CONSTRAINT discussion_like_discussion_id_fkey FOREIGN KEY (discussion_id) REFERENCES public.film_discussion(id) ON DELETE CASCADE;


--
-- Name: discussion_message discussion_message_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_message
    ADD CONSTRAINT discussion_message_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: discussion_message discussion_message_deleted_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_message
    ADD CONSTRAINT discussion_message_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: discussion_message discussion_message_discussion_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_message
    ADD CONSTRAINT discussion_message_discussion_id_fkey FOREIGN KEY (discussion_id) REFERENCES public.film_discussion(id) ON DELETE CASCADE;


--
-- Name: discussion_message discussion_message_quote_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_message
    ADD CONSTRAINT discussion_message_quote_id_fkey FOREIGN KEY (quote_id) REFERENCES public.discussion_message(id) ON DELETE SET NULL;


--
-- Name: discussion_photo discussion_photo_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_photo
    ADD CONSTRAINT discussion_photo_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.discussion_message(id) ON DELETE CASCADE;


--
-- Name: discussion_reaction discussion_reaction_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_reaction
    ADD CONSTRAINT discussion_reaction_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: discussion_reaction discussion_reaction_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_reaction
    ADD CONSTRAINT discussion_reaction_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.discussion_message(id) ON DELETE CASCADE;


--
-- Name: episode episode_season_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.episode
    ADD CONSTRAINT episode_season_fkey FOREIGN KEY (film_id, season_number) REFERENCES public.season(film_id, season_number) ON DELETE CASCADE;


--
-- Name: file_cleanup_queue file_cleanup_queue_file_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.file_cleanup_queue
    ADD CONSTRAINT file_cleanup_queue_file_id_fkey FOREIGN KEY (file_id) REFERENCES public.file(id) ON DELETE CASCADE;


--
-- Name: file file_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.file
    ADD CONSTRAINT file_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.account(id) ON DELETE SET NULL;


--
-- Name: film_country film_country_country_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_country
    ADD CONSTRAINT film_country_country_id_fkey FOREIGN KEY (country_id) REFERENCES public.country(id) ON DELETE RESTRICT;


--
-- Name: film_country film_country_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_country
    ADD CONSTRAINT film_country_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_discussion film_discussion_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_discussion
    ADD CONSTRAINT film_discussion_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_file film_file_file_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_file
    ADD CONSTRAINT film_file_file_id_fkey FOREIGN KEY (file_id) REFERENCES public.file(id) ON DELETE RESTRICT;


--
-- Name: film_file film_file_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_file
    ADD CONSTRAINT film_file_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_genre film_genre_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_genre
    ADD CONSTRAINT film_genre_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_genre film_genre_genre_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_genre
    ADD CONSTRAINT film_genre_genre_id_fkey FOREIGN KEY (genre_id) REFERENCES public.genre(id) ON DELETE RESTRICT;


--
-- Name: film_location film_location_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_location
    ADD CONSTRAINT film_location_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_location_photo film_location_photo_film_location_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_location_photo
    ADD CONSTRAINT film_location_photo_film_location_id_fkey FOREIGN KEY (film_location_id) REFERENCES public.film_location(id) ON DELETE CASCADE;


--
-- Name: film_person film_person_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_person
    ADD CONSTRAINT film_person_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_person film_person_person_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_person
    ADD CONSTRAINT film_person_person_id_fkey FOREIGN KEY (person_id) REFERENCES public.person(id) ON DELETE CASCADE;


--
-- Name: film_person film_person_role_type_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_person
    ADD CONSTRAINT film_person_role_type_id_fkey FOREIGN KEY (role_type_id) REFERENCES public.role_type(id) ON DELETE RESTRICT;


--
-- Name: film_rating film_rating_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating
    ADD CONSTRAINT film_rating_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: film_rating_daily film_rating_daily_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating_daily
    ADD CONSTRAINT film_rating_daily_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_rating film_rating_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating
    ADD CONSTRAINT film_rating_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_rating_history film_rating_history_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating_history
    ADD CONSTRAINT film_rating_history_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: film_rating_history film_rating_history_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating_history
    ADD CONSTRAINT film_rating_history_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_revision film_revision_changed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_revision
    ADD CONSTRAINT film_revision_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: film_revision film_revision_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_revision
    ADD CONSTRAINT film_revision_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_similar_ranking film_similar_ranking_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_similar_ranking
    ADD CONSTRAINT film_similar_ranking_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_similar_ranking film_similar_ranking_similar_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_similar_ranking
    ADD CONSTRAINT film_similar_ranking_similar_film_id_fkey FOREIGN KEY (similar_film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_tmdb_keyword film_tmdb_keyword_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_tmdb_keyword
    ADD CONSTRAINT film_tmdb_keyword_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_tmdb_keyword film_tmdb_keyword_keyword_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_tmdb_keyword
    ADD CONSTRAINT film_tmdb_keyword_keyword_id_fkey FOREIGN KEY (keyword_id) REFERENCES public.tmdb_keyword(id) ON DELETE CASCADE;


--
-- Name: folder folder_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder
    ADD CONSTRAINT folder_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: folder_item folder_item_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder_item
    ADD CONSTRAINT folder_item_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: folder_item folder_item_folder_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder_item
    ADD CONSTRAINT folder_item_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES public.folder(id) ON DELETE CASCADE;


--
-- Name: folder_item folder_item_person_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.folder_item
    ADD CONSTRAINT folder_item_person_id_fkey FOREIGN KEY (person_id) REFERENCES public.person(id) ON DELETE CASCADE;


--
-- Name: moderation_task moderation_task_decided_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_task
    ADD CONSTRAINT moderation_task_decided_by_fkey FOREIGN KEY (decided_by) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: moderation_task moderation_task_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_task
    ADD CONSTRAINT moderation_task_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.discussion_message(id) ON DELETE CASCADE;


--
-- Name: moderation_task moderation_task_review_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_task
    ADD CONSTRAINT moderation_task_review_id_fkey FOREIGN KEY (review_id) REFERENCES public.review(id) ON DELETE CASCADE;


--
-- Name: notification notification_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: notification notification_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification
    ADD CONSTRAINT notification_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE SET NULL;


--
-- Name: notification_push_outbox notification_push_outbox_notification_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_push_outbox
    ADD CONSTRAINT notification_push_outbox_notification_id_fkey FOREIGN KEY (notification_id) REFERENCES public.notification(id) ON DELETE CASCADE;


--
-- Name: notification_push_outbox notification_push_outbox_subscription_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_push_outbox
    ADD CONSTRAINT notification_push_outbox_subscription_id_fkey FOREIGN KEY (subscription_id) REFERENCES public.push_subscription(id) ON DELETE CASCADE;


--
-- Name: person person_photo_file_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.person
    ADD CONSTRAINT person_photo_file_id_fkey FOREIGN KEY (photo_file_id) REFERENCES public.file(id) ON DELETE SET NULL;


--
-- Name: push_subscription push_subscription_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.push_subscription
    ADD CONSTRAINT push_subscription_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: release_subscription_reminder release_reminder_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_subscription_reminder
    ADD CONSTRAINT release_reminder_account_id_fkey FOREIGN KEY (account_id, film_id) REFERENCES public.release_subscription(account_id, film_id) ON DELETE CASCADE;


--
-- Name: release_reminder_processing release_reminder_processing_account_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_reminder_processing
    ADD CONSTRAINT release_reminder_processing_account_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: release_reminder_processing release_reminder_processing_film_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_reminder_processing
    ADD CONSTRAINT release_reminder_processing_film_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: release_subscription release_subscription_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_subscription
    ADD CONSTRAINT release_subscription_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE CASCADE;


--
-- Name: release_subscription release_subscription_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.release_subscription
    ADD CONSTRAINT release_subscription_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: review review_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review
    ADD CONSTRAINT review_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: review review_deleted_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review
    ADD CONSTRAINT review_deleted_by_fkey FOREIGN KEY (deleted_by) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: review review_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review
    ADD CONSTRAINT review_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: review_revision review_revision_review_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_revision
    ADD CONSTRAINT review_revision_review_id_fkey FOREIGN KEY (review_id) REFERENCES public.review(id) ON DELETE CASCADE;


--
-- Name: role_permission role_permission_permission_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permission
    ADD CONSTRAINT role_permission_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES public.permission(id) ON DELETE CASCADE;


--
-- Name: role_permission role_permission_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permission
    ADD CONSTRAINT role_permission_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.role(id) ON DELETE CASCADE;


--
-- Name: search_query search_query_visit_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.search_query
    ADD CONSTRAINT search_query_visit_id_fkey FOREIGN KEY (visit_id) REFERENCES public.visit(id) ON DELETE CASCADE;


--
-- Name: season season_film_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.season
    ADD CONSTRAINT season_film_fkey FOREIGN KEY (film_id, film_type) REFERENCES public.film(id, film_type) ON DELETE CASCADE;


--
-- Name: similar_film similar_film_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.similar_film
    ADD CONSTRAINT similar_film_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: similar_film similar_film_similar_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.similar_film
    ADD CONSTRAINT similar_film_similar_film_id_fkey FOREIGN KEY (similar_film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: visit visit_account_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.visit
    ADD CONSTRAINT visit_account_id_fkey FOREIGN KEY (account_id) REFERENCES public.account(id) ON DELETE RESTRICT;


--
-- Name: visit visit_traffic_source_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.visit
    ADD CONSTRAINT visit_traffic_source_id_fkey FOREIGN KEY (traffic_source_id) REFERENCES public.traffic_source(id) ON DELETE RESTRICT;


--
-- Name: visit visit_visitor_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.visit
    ADD CONSTRAINT visit_visitor_id_fkey FOREIGN KEY (visitor_id) REFERENCES public.visitor(id) ON DELETE CASCADE;


--
-- PostgreSQL database dump complete
--

\unrestrict LhTTo8F8vNBruJGqgOVUuom2r2s8dHEHhs7hx9OpfdRa1Q0ainCAsrWjL35Mw9N

