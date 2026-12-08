# ДЗ3. Администрирование PostgreSQL

## Окружение

Docker Compose >= 2.24.4, PostgreSQL 18.1, Go 1.26 и драйвер
`github.com/jackc/pgx/v5/stdlib` версии 5.11.0. Один `go.mod` в корне,
для работы с БД используется `database/sql`, без ORM и SQL-билдеров.
Образы приложения собираются на `golang:1.26-alpine`.
Локальные Go-проверки выполнены Go 1.27.1 на Windows.

Стенд `onlyseans-db3` использует отдельные контейнеры, сеть и тома.
Gateway принимает HTTP, auth, user, persons, catalog и reviews общаются по gRPC.
С PostgreSQL работают user, persons, catalog и reviews - по одному экземпляру.
Приложение читает каталог, профиль и отзывы; создаёт пользователей и отзывы,
обновляет оценки и профиль, добавляет и удаляет избранное.
Предполагаемое SLA - 3 секунды на обычный запрос, предел контекста RPC - 5 секунд.

Файлы ДЗ находятся в `deploy/db3`: конфигурация PostgreSQL, роли, сценарии
проверок и мониторинга. Результаты сохранены в `deploy/db3/evidence`.

## Запуск

Команды выполняются из корня проекта. На Windows запустить Docker Desktop,
затем в PowerShell:

```powershell
.\deploy\db3\setup.ps1
.\deploy\db3\run-local.ps1
```

`setup.ps1` создаёт `.env.db3` и `.redis-password` со случайными паролями.
Пример переменных - `env.example`; существующие секреты не перезаписываются.
Эти файлы исключены из Git. Для просмотра Compose использовать `config --quiet`,
чтобы не выводить пароли.

`run-local.ps1` собирает стенд, применяет права, проверяет БД и API,
строит pgBadger, снимает метрики под нагрузкой и записывает sqlmap.
При первом запуске схема и данные загружаются через `apply_all.sql`,
затем `init.sh` применяет роли. На существующей БД права повторно применяет
`apply-role.sh`; init-скрипты повторно не выполняются.

На Linux отдельные этапы запускаются так:

```bash
sh deploy/db3/setup.sh
dc() { docker compose --env-file .env.db3 -p onlyseans-db3 -f docker-compose.yaml -f deploy/db3/compose.yaml "$@"; }
dc --profile dev up -d --build
dc build tools
dc run --rm -T tools /work/apply-role.sh
dc run --rm -T tools /work/verify.sh
dc run --rm -T tools /work/report.sh
sh deploy/db3/status.sh
```

| Сервис | Адрес на компьютере |
| --- | --- |
| API | http://127.0.0.1:18080 |
| PostgreSQL | 127.0.0.1:15433 |
| Prometheus | http://127.0.0.1:19090 |
| Grafana | http://127.0.0.1:13000 |
| Файловое хранилище | 127.0.0.1:28050, 127.0.0.1:28051 |

## Роли и безопасные запросы

`db3_owner` применяется для инициализации и миграций.
Приложение подключается под `onlyseans_app`: LOGIN без административных
флагов, владения объектами и членства в других ролях.

`roles.sql` выдаёт права на конкретные таблицы: SELECT на справочники,
необходимые INSERT/UPDATE/DELETE на рабочие данные и только INSERT на историю.
Для `folder` разрешён UPSERT, для `folder_item` - добавление и удаление.
Удаление account/review и истории напрямую запрещено.
UPDATE на файлы, очереди и подписки нужен также для блокирующих SELECT.
USAGE последовательностей разрешён только для таблиц с INSERT.
CREATE, DDL и TRUNCATE приложению не разрешены.

После добавления таблицы миграцией обновить список в `roles.sql`, применить
его от владельца и проверить основной сценарий API. Права на будущие таблицы
автоматически не выдаются; старые прямые разрешения сбрасываются перед выдачей.

Внешние значения передаются через `$1`, `$2`. Сортировки выбираются из
фиксированного списка через `switch`. LIKE-экранирование обрабатывает `%`, `_`, `!`.
Проверены обычный поиск, `O'Reilly` и SQL-подобная строка `' OR 1=1 --`.

## Соединения и таймауты

Пул создаётся один раз при запуске сервиса: 10 открытых, 5 простаивающих
соединений, время жизни 30 минут. Ожидание соединения ограничено контекстом RPC
в 5 секунд; более ранний дедлайн клиента сохраняется.

`max_connections=80`: 4 пула по 10 + 10 для миграций и мониторинга +
10 для административных клиентов + 20 резерва, включая 3 superuser-reserved.
Лимит роли приложения - 40. При увеличении числа реплик расчёт нужно обновить.

Для роли настроены `statement_timeout=2s`, `lock_timeout=500ms`,
`idle_in_transaction_session_timeout=10s`. Долгий запрос отменяется раньше
предполагаемого SLA, блокировка - раньше общего таймаута запроса.
Настройки наследуют новые соединения; после изменения роли перезапустить
DB-сервисы. Драйвер возвращает ошибку операции без автоматического повтора записи.

## Сеть и диагностика

PostgreSQL слушает интерфейсы контейнера через `listen_addresses='*'`.
Host-порт доступен только на loopback. `pg_hba.conf` разрешает SCRAM для
loopback и сети `172.30.93.0/24`, остальные подключения отклоняются.
Локальный Unix socket использует trust для инициализации внутри контейнера.
При конфликте подсети одновременно изменить Compose и HBA.

`postgresql.conf` подключает `db3.conf`; HBA задаётся отдельным `hba_file`.
После изменения параметров предзагрузки и logging_collector нужен рестарт БД.

| Настройка | Значение и назначение |
| --- | --- |
| logging_collector | CSV-логи в `PGDATA/log`, включая ошибки |
| Ротация | Раз в сутки или при размере 20 MB |
| log_min_duration_statement | 200 ms: отбор медленных запросов относительно SLA 3 s |
| pg_stat_statements | Предзагрузка, расширение в рабочей БД, track=all |
| auto_explain | От 100 ms: планы до порога slow-log; analyze и buffers включены |
| auto_explain timing / sample_rate | off / 1: каждый подходящий запрос при учебной нагрузке |

`verify.sh` проверяет действующие значения, источник настроек и pending_restart,
роль, разрешённые операции и отказы с SQLSTATE 42501. `pg_sleep(3)` демонстрирует
statement_timeout (57014), две сессии на probe-таблице - lock_timeout (55P03).
Изменения probe откатываются. Через API проверяются регистрация, сессия,
профиль, избранное, каталог, актёры, отзывы и поиск, включая 20 параллельных запросов.

`report.sh` строит pgBadger из реальных CSV-логов PostgreSQL. Отдельно
сохранены ошибки, медленные запросы, статистика pg_stat_statements и планы auto_explain.

## Мониторинг и результаты

`status.sh` показывает CPU, RAM и NET I/O каждого сервиса и PostgreSQL.
Скорость сети рассчитывается по разности байтов между снимками, делённой на время.
В Prometheus доступны:

```promql
sum(rate(HTTP_requests_total{job="backend"}[1m]))
sum by(job,method)(rate(grpc_requests_total[1m]))
sum by(job,code)(rate(grpc_requests_total{code!="OK"}[1m]))
```

Проверки выполнены 8 декабря 2026 года на PostgreSQL 18.1.
Сняты три выборки CPU/RAM/сети под нагрузкой; измеренный HTTP rate - 5.145 запроса/с.
RPC-метрики доступны для пяти gRPC-сервисов.

| Результат | Файлы в `evidence` |
| --- | --- |
| Роли, таймауты, API, запросы | `database-checks.txt` |
| Ошибки, медленные запросы, планы | `sql-errors.txt`, `slow-queries.txt`, `auto-explain.txt` |
| Отчёт pgBadger 13.4 | `pgbadger.html` |
| CPU, RAM, сеть | `container-stats-*.json`, `metrics-summary.md` |
| HTTP/RPC rate | `http-rps.json`, `rpc-rps.json` |
| Проверка SQL-инъекций | `sqlmap-films.txt`, `sqlmap-persons.txt`, `sqlmap.cast` |

`go vet ./...`, `go test ./...`, `go build ./...` и gofmt прошли.
Проверки с integration-тегами и race не запускались.

## Бонус: sqlmap

Проверены GET `/api/search/films` и `/api/search/persons`, параметры `q` и `limit`.
Полные команды сохраняет `sqlmap.sh`; параметры прогона:

```text
--batch --level=1 --risk=1 --threads=1 --timeout=10 --retries=1
--technique=BEU --flush-session --disable-coloring
```

В двух прогонах инъекции не обнаружены. Результат относится к проверенным
адресам и параметрам. На часть некорректных значений получен HTTP 400.

[Запись запуска и результата](https://asciinema.org/a/i6mimKZF4Ff80yYk).
Файл `sqlmap.cast` соответствует опубликованной записи.
Для повторной ручной записи и просмотра в PowerShell:

```powershell
.\deploy\db3\manual-demo.ps1 Prepare
.\deploy\db3\manual-demo.ps1 Record
.\deploy\db3\manual-demo.ps1 Play
```
