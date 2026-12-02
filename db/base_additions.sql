BEGIN;
CREATE EXTENSION IF NOT EXISTS btree_gist;
SET check_function_bodies=false;
ALTER TABLE public."account" ADD COLUMN "first_name" text;
ALTER TABLE public."account" ADD COLUMN "gender" text;
ALTER TABLE public."account" ADD COLUMN "birth_date" date;
ALTER TABLE public."account" ADD COLUMN "bio" text;
ALTER TABLE public."account" ADD COLUMN "is_private" boolean DEFAULT false NOT NULL;
ALTER TABLE public."collection" ADD COLUMN "created_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."collection" ADD COLUMN "updated_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."collection_film" ADD COLUMN "created_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."file" ADD COLUMN "updated_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."film_file" ADD COLUMN "created_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."film_genre" ADD COLUMN "created_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."folder" ADD COLUMN "is_private" boolean DEFAULT true NOT NULL;
ALTER TABLE public."folder_item" ADD COLUMN "id" bigint GENERATED ALWAYS AS IDENTITY NOT NULL;
ALTER TABLE public."folder_item" ADD COLUMN "person_id" bigint;
ALTER TABLE public."genre" ADD COLUMN "created_at" timestamp with time zone DEFAULT now() NOT NULL;
ALTER TABLE public."genre" ADD COLUMN "updated_at" timestamp with time zone DEFAULT now() NOT NULL;
CREATE OR REPLACE FUNCTION public.set_updated_at()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
    NEW.updated_at := now();
    RETURN NEW;
END;
$function$
;
CREATE OR REPLACE FUNCTION public.anonymize_account(target_id bigint)
 RETURNS void
 LANGUAGE plpgsql
AS $function$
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
$function$
;
CREATE OR REPLACE FUNCTION public.write_film_rating_history()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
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
$function$
;
CREATE OR REPLACE FUNCTION public.current_account_id()
 RETURNS bigint
 LANGUAGE plpgsql
 STABLE
AS $function$
DECLARE
    raw_value text := current_setting('app.account_id', true);
BEGIN
    IF raw_value IS NULL OR raw_value = '' THEN
        RETURN NULL;
    END IF;

    RETURN raw_value::bigint;
END;
$function$
;
CREATE OR REPLACE FUNCTION public.write_film_revision()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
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
$function$
;
CREATE OR REPLACE FUNCTION public.write_review_revision()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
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
$function$
;
CREATE OR REPLACE FUNCTION public.write_account_role_history()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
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
$function$
;
CREATE OR REPLACE FUNCTION public.file_has_references(target bigint)
 RETURNS boolean
 LANGUAGE plpgsql
AS $function$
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
$function$
;
CREATE OR REPLACE FUNCTION public.enqueue_detached_file()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
DECLARE old_id bigint;
BEGIN
 old_id := (to_jsonb(OLD)->>TG_ARGV[0])::bigint;
 IF old_id IS NOT NULL AND (TG_OP='DELETE' OR old_id IS DISTINCT FROM (to_jsonb(NEW)->>TG_ARGV[0])::bigint) THEN
  INSERT INTO file_cleanup_queue(file_id) SELECT id FROM file WHERE id=old_id ON CONFLICT DO NOTHING;
 END IF;
 RETURN NULL;
END;
$function$
;
CREATE OR REPLACE FUNCTION public.enqueue_deleted_object()
 RETURNS trigger
 LANGUAGE plpgsql
AS $function$
BEGIN
 IF OLD.storage_key IS NOT NULL THEN
  INSERT INTO object_deletion_queue(bucket,storage_key,storage_endpoint) VALUES(OLD.storage_bucket,OLD.storage_key,OLD.storage_endpoint);
 END IF;
 RETURN NULL;
END;
$function$
;
--
-- PostgreSQL database dump
--

\restrict H8rOfsQ8kftlb78b0UWNagd7uDy0NljmneDgSiyWP9KHxq7zGcBurt6IQt6o2Zl

-- Dumped from database version 18.7 (Debian 18.7-1.pgdg13+5)
-- Dumped by pg_dump version 18.7 (Debian 18.7-1.pgdg13+5)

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

SET default_tablespace = '';

SET default_table_access_method = heap;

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
    CONSTRAINT discussion_message_deleted_pair_check CHECK (((deleted_at IS NULL) = (deleted_by IS NULL))),
    CONSTRAINT discussion_message_message_text_check CHECK (((length(message_text) >= 1) AND (length(message_text) <= 4000)))
);


--
-- Name: TABLE discussion_message; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.discussion_message IS 'Сообщение в обсуждении фильма. Отправляется и принимается по вебсокету.';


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
-- Name: film_discussion; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.film_discussion (
    id bigint NOT NULL,
    film_id bigint NOT NULL,
    is_closed boolean DEFAULT false NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: TABLE film_discussion; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.film_discussion IS 'Комната обсуждения фильма, одна на фильм.';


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
-- Name: account_role_history account_role_history_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.account_role_history
    ADD CONSTRAINT account_role_history_pkey PRIMARY KEY (id);


--
-- Name: analytic_event analytic_event_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.analytic_event
    ADD CONSTRAINT analytic_event_pkey PRIMARY KEY (id);


--
-- Name: discussion_message discussion_message_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.discussion_message
    ADD CONSTRAINT discussion_message_pkey PRIMARY KEY (id);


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
-- Name: film_discussion film_discussion_film_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_discussion
    ADD CONSTRAINT film_discussion_film_id_key UNIQUE (film_id);


--
-- Name: film_discussion film_discussion_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_discussion
    ADD CONSTRAINT film_discussion_pkey PRIMARY KEY (id);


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
-- Name: film_revision film_revision_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_revision
    ADD CONSTRAINT film_revision_pkey PRIMARY KEY (id);


--
-- Name: moderation_task moderation_task_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.moderation_task
    ADD CONSTRAINT moderation_task_pkey PRIMARY KEY (id);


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
-- Name: review_revision review_revision_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_revision
    ADD CONSTRAINT review_revision_pkey PRIMARY KEY (id);


--
-- Name: search_query search_query_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.search_query
    ADD CONSTRAINT search_query_pkey PRIMARY KEY (id);


--
-- Name: similar_film similar_film_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.similar_film
    ADD CONSTRAINT similar_film_pkey PRIMARY KEY (film_id, similar_film_id);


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
-- Name: moderation_task_message_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX moderation_task_message_pending_idx ON public.moderation_task USING btree (message_id) WHERE ((status = 'pending'::text) AND (message_id IS NOT NULL));


--
-- Name: moderation_task_review_pending_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX moderation_task_review_pending_idx ON public.moderation_task USING btree (review_id) WHERE ((status = 'pending'::text) AND (review_id IS NOT NULL));


--
-- Name: account_ban account_ban_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER account_ban_set_updated_at BEFORE UPDATE ON public.account_ban FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: discussion_message discussion_message_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER discussion_message_set_updated_at BEFORE UPDATE ON public.discussion_message FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: event_type event_type_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER event_type_set_updated_at BEFORE UPDATE ON public.event_type FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: film_discussion film_discussion_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER film_discussion_set_updated_at BEFORE UPDATE ON public.film_discussion FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: moderation_task moderation_task_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER moderation_task_set_updated_at BEFORE UPDATE ON public.moderation_task FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


--
-- Name: page page_set_updated_at; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER page_set_updated_at BEFORE UPDATE ON public.page FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();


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
-- Name: film_discussion film_discussion_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_discussion
    ADD CONSTRAINT film_discussion_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


--
-- Name: film_rating_daily film_rating_daily_film_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.film_rating_daily
    ADD CONSTRAINT film_rating_daily_film_id_fkey FOREIGN KEY (film_id) REFERENCES public.film(id) ON DELETE CASCADE;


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
-- Name: review_revision review_revision_review_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.review_revision
    ADD CONSTRAINT review_revision_review_id_fkey FOREIGN KEY (review_id) REFERENCES public.review(id) ON DELETE CASCADE;


--
-- Name: search_query search_query_visit_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.search_query
    ADD CONSTRAINT search_query_visit_id_fkey FOREIGN KEY (visit_id) REFERENCES public.visit(id) ON DELETE CASCADE;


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

\unrestrict H8rOfsQ8kftlb78b0UWNagd7uDy0NljmneDgSiyWP9KHxq7zGcBurt6IQt6o2Zl


SET search_path=public,pg_catalog;
CREATE TRIGGER role_set_updated_at BEFORE UPDATE ON public.role FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER permission_set_updated_at BEFORE UPDATE ON public.permission FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER account_set_updated_at BEFORE UPDATE ON public.account FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER file_set_updated_at BEFORE UPDATE ON public.file FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER film_set_updated_at BEFORE UPDATE ON public.film FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER genre_set_updated_at BEFORE UPDATE ON public.genre FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER season_set_updated_at BEFORE UPDATE ON public.season FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER episode_set_updated_at BEFORE UPDATE ON public.episode FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER person_set_updated_at BEFORE UPDATE ON public.person FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER role_type_set_updated_at BEFORE UPDATE ON public.role_type FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER film_person_set_updated_at BEFORE UPDATE ON public.film_person FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER film_rating_set_updated_at BEFORE UPDATE ON public.film_rating FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER film_rating_write_history AFTER INSERT OR UPDATE ON public.film_rating FOR EACH ROW EXECUTE FUNCTION public.write_film_rating_history();
CREATE TRIGGER review_set_updated_at BEFORE UPDATE ON public.review FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER folder_set_updated_at BEFORE UPDATE ON public.folder FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER collection_set_updated_at BEFORE UPDATE ON public.collection FOR EACH ROW EXECUTE FUNCTION public.set_updated_at();
CREATE TRIGGER film_write_revision BEFORE UPDATE ON public.film FOR EACH ROW EXECUTE FUNCTION public.write_film_revision();
CREATE TRIGGER review_write_revision BEFORE UPDATE ON public.review FOR EACH ROW EXECUTE FUNCTION public.write_review_revision();
CREATE TRIGGER account_write_role_history AFTER INSERT OR UPDATE OF role_id ON public.account FOR EACH ROW EXECUTE FUNCTION public.write_account_role_history();
CREATE UNIQUE INDEX IF NOT EXISTS rk3_folder_item_film_key ON folder_item(folder_id,film_id);
ALTER TABLE folder_item DROP CONSTRAINT IF EXISTS folder_item_pkey;
ALTER TABLE folder_item ADD CONSTRAINT folder_item_pkey PRIMARY KEY(id);
ALTER TABLE folder_item ALTER COLUMN film_id DROP NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS folder_item_folder_person_key ON folder_item(folder_id,person_id);
CREATE TABLE IF NOT EXISTS rk3_deployment_migrations(name text PRIMARY KEY,applied_at timestamptz NOT NULL DEFAULT now());
INSERT INTO rk3_deployment_migrations(name) VALUES('dev-d2f4f40-base') ON CONFLICT DO NOTHING;
COMMIT;
