# Пересчёт похожих фильмов и сериалов

## Расчёт

1. `filtered_keywords` отбирает связи с тегами TMDB. `NOT EXISTS` исключает только точные совпадения `LOWER(BTRIM(name))` со списком из миграции `000045`. Исходные теги и связи остаются в БД.
2. `keyword_counts` считает разрешённые теги каждого произведения. `keyword_overlap` считает общие разрешённые теги один раз для пары `first_id < second_id`. `candidate_pairs` оставляет пары одного типа.
3. `genre_counts` считает жанры, а `genre_overlap` — общие жанры кандидатов. При пустых или непересекающихся множествах жанров коэффициент Жаккара равен нулю.
4. `directors` собирает уникальные связи с режиссёрами. `director_matches` оставляет одну строку на пару с общим режиссёром. Этот признак добавляется только к уже отобранным кандидатам.
5. `scores` вычисляет коэффициенты Жаккара с делением `numeric` и итоговую оценку `keyword_score * (0.4 + 0.6 * genre_score) * (1 + 0.3 * same_director) / 1.3`. Общий режиссёр увеличивает оценку на 30% один раз. Теоретический максимум равен 1.
6. `directed_scores` использует оценку пары в обоих направлениях. `ranking` независимо нумерует кандидатов для каждого фильма по убыванию оценки и возрастанию `similar_film_id`. Записываются первые 10 позиций или все кандидаты, если их меньше.

[`update_similar.sql`](update_similar.sql) удаляет старый рейтинг и записывает новый в одной транзакции. Блокировка сериализует параллельные пересчёты. Читатели продолжают видеть последнюю зафиксированную выдачу, в том числе при откате ошибочного пересчёта.

## Миграция и запуск

Из корня бэкенда с настроенным Compose и запущенной базой. Для рабочей базы сначала сделайте резервную копию.

```bash
docker compose up -d --wait db
docker compose run --rm --no-deps calendar-migrate
docker compose exec -T db sh -c 'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' <<'SQL'
SELECT version FROM calendar_schema_migrations WHERE version = 45;
SELECT keyword_name FROM recommendation_keyword_exclusion ORDER BY keyword_name;
SQL
make update_similar
```

На пустом томе `apply_all.sql` применяет и регистрирует миграцию вместе с остальной схемой. Миграция добавляет 17 исключений. Номер `000045` учитывает версии `40–44`, уже зарегистрированные в дампе действующего каталога. Если нужно сравнить две выдачи до пересчёта, выполните `compare_similar.sql` после миграции. Запрос рассчитывает обе формулы для восьми заданных фильмов и не меняет `film_similar_ranking`. Пустой `film_id` означает, что точное название не найдено.

```bash
docker compose exec -T db sh -c 'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -f /schema/db/compare_similar.sql'
```

## Проверки

```sql
SELECT count(*) AS recommendations, count(DISTINCT film_id) AS films_with_results,
       min(score) AS min_score, max(score) AS max_score
FROM film_similar_ranking;

SELECT ranking.position, similar.id, similar.title, ranking.score
FROM film_similar_ranking AS ranking
JOIN film AS source ON source.id = ranking.film_id
JOIN film AS similar ON similar.id = ranking.similar_film_id
WHERE source.title = 'Интерстеллар'
ORDER BY source.id, ranking.position;

-- Ожидается пустой результат.
SELECT ranking.film_id, ranking.similar_film_id
FROM film_similar_ranking AS ranking
JOIN film AS source ON source.id = ranking.film_id
JOIN film AS similar ON similar.id = ranking.similar_film_id
WHERE source.film_type <> similar.film_type OR NOT EXISTS (
    SELECT 1
    FROM film_tmdb_keyword AS a
    JOIN film_tmdb_keyword AS b ON b.keyword_id = a.keyword_id
    JOIN tmdb_keyword AS tk ON tk.id = a.keyword_id
    WHERE a.film_id = source.id AND b.film_id = similar.id
      AND NOT EXISTS (
          SELECT 1 FROM recommendation_keyword_exclusion AS exclusion
          WHERE LOWER(BTRIM(tk.name)) = exclusion.keyword_name
      )
);
```

Для проверки сквозной выдачи вызовите `GET /films/{id}/similar` у API Gateway и сравните порядок с SQL. В локальной копии базы можно выполнить тест с временными таблицами и получить план вычислительной части без обновления рейтинга.

```bash
docker compose exec -T db sh -c 'psql -X -U "$POSTGRES_USER" -d "$POSTGRES_DB" -f /schema/db/tests/similar.sql'

{
  printf '%s\n' 'EXPLAIN (ANALYZE, BUFFERS)'
  sed -n '/^WITH filtered_keywords AS (/,/^COMMIT;/p' db/update_similar.sql |
    sed '/^INSERT INTO film_similar_ranking /d; /^COMMIT;/d'
} | docker compose exec -T db sh -c 'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
```

### Результаты локальной проверки

На PostgreSQL 18.7 восстановили локальный дамп с 3 142 произведениями, 46 304 связями с тегами и 7 452 связями с жанрами. Миграция установилась и на чистой базе, и на копии дампа. Повторный запуск миграции оставил 17 исключений. Down-миграция удалила таблицу, после чего её удалось снова создать штатным обновлением схемы.

Пересчёт сохранил 31 041 рекомендацию для 3 127 произведений. Повторный запуск дал идентичный рейтинг, а искусственная ошибка вставки оставила старый рейтинг. Обе формулы в сравнительном запросе сверили с результатами отдельных пересчётов, включая исходный SQL из PR №50. В дампе есть фильм и сериал «Джентльмены», которые сравниваются отдельно. «Кунг-фу Панда 2» в этой копии каталога отсутствует.

Локальные Catalog Service и API Gateway вернули `200` для `/films/{id}/similar`. Десять идентификаторов в ответах для «Интерстеллара» и обеих версий «Джентльменов» совпали с порядком в базе. Команда `make -n update_similar` подтвердила путь к расчётному SQL, который был выполнен напрямую через локальный `psql`.

`EXPLAIN (ANALYZE, BUFFERS)` для вычислительной части занял 6,15 с на этой машине. План показал 1 470 попаданий в общий кеш и 21 773 чтения и 24 654 записи временных блоков. Это замер на локальной копии базы.

## Откат

На время отката приостановите автоматический деплой и пересчёт. Верните предыдущую версию `db/update_similar.sql` и выполните `make update_similar`. Это пересчитает выдачу по старой формуле с текущими исходными данными и заменит её транзакционно. Исходный запрос из PR №50 доступен через `git show 4cbec2b:db/update_similar.sql`.

Если нужен также откат схемы, разверните предыдущую версию скриптов применения и регистрации миграций, чтобы `000045` не применилась снова. Выполните down-миграцию и удалите запись о версии в одной транзакции. Используйте копию down-файла из новой версии, если его уже нет в развёрнутом checkout:

```bash
migration_commit='SHA коммита с миграцией'
down_file=$(mktemp)
git show "${migration_commit}:services/catalog/db/migrations/000045_recommendation_keyword_exclusion.down.sql" > "$down_file" &&
{
  printf '%s\n' 'BEGIN;' 'SELECT pg_advisory_xact_lock(2026020019);'
  cat "$down_file"
  printf '%s\n' 'DELETE FROM calendar_schema_migrations WHERE version = 45;' 'COMMIT;'
} | docker compose exec -T db sh -c 'psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"'
rm -- "$down_file"
```
