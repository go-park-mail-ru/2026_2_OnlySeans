CREATE INDEX film_russia_premiere_idx ON public.film USING btree (russia_premiere_date, id) WHERE (russia_premiere_date IS NOT NULL);
CREATE INDEX film_search_original_title_idx ON public.film USING gin (lower(original_title) gin_trgm_ops);
CREATE INDEX film_search_title_idx ON public.film USING gin (lower(title) gin_trgm_ops);
