# PostgreSQL

PostgreSQL 16, Go/pgx, Docker Compose. Данные: профили, посты, сообщества, чаты и настройки. Шесть сервисов: auth, user, posts, community, onlineconf и backend — по одному экземпляру. Целевое время операции — до 1 с, предположение требует измерений.

Приложение читает, создаёт и изменяет профили, посты, сообщества, сообщения и настройки; отдельные записи удаляются. Приложение и БД находятся в одной Docker-сети. Конфигурация и скрипты PostgreSQL — в `db/admin`, мониторинг — в `deploy`.

## Доступ и пул

Миграции выполняются административной ролью, приложение — `kvmm_app`, мониторинг — `kvmm_monitor`. Пароли хранятся вне репозитория. После миграций права на новые таблицы и последовательности выдаются отдельно.

Пул: до 4 соединений на сервис, ожидание — 2 с, затем запрос завершается ошибкой. `max_connections=40`: 24 для сервисов, 13 для миграций, мониторинга, администрирования и запаса, 3 зарезервированы PostgreSQL. При масштабировании расчёт необходимо обновить.

PostgreSQL слушает Docker-сеть (`listen_addresses='*'`); на хосте порт доступен через `127.0.0.1:5432`. `pg_hba.conf` требует SCRAM. Перед применением проверить пароли существующих ролей.

Первоначальная настройка ролей после резервного копирования:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/application-role.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_app"'
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/monitoring-role.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_monitor"'
```

Указать `POSTGRES_APP_USER` и `POSTGRES_APP_PASSWORD` в `deploy/.env`. Создать `deploy/postgres-exporter.env` по примеру рядом, указать базу и пароль роли мониторинга. Пересоздать сервисы для применения настроек.

Для уже созданной роли право блокировки сообщений выдать отдельно (скрипт создания роли повторно не запускать):

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/grant-message-lock.sql
```

`UPDATE (message_text)` необходим для `SELECT ... FOR UPDATE` при ответе и пересылке; он также разрешает изменение этого столбца. Перезапуск сервисов не требуется.

`main.conf` подключает `PGDATA/postgresql.conf` и `diagnostics.conf`; Compose отдельно задаёт `pg_hba.conf`. Локальный запуск после настройки и миграций:

```sh
docker compose -f compose.yaml -f compose.local.yaml up -d --no-build
```

После изменения конфигурации, требующего перезапуска, пересоздать PostgreSQL с сохранением тома, затем переподключить сервисы:

```sh
docker compose -f compose.yaml -f compose.local.yaml up -d --no-deps --force-recreate postgres
docker compose -f compose.yaml -f compose.local.yaml up -d --no-build --force-recreate auth backend community onlineconf posts user
```

Фактические настройки и соединения:

```sh
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW config_file; SHOW hba_file; SHOW max_connections; SHOW listen_addresses; SHOW shared_preload_libraries; SHOW logging_collector; SELECT type, address, auth_method, error FROM pg_hba_file_rules; SELECT usename, state, count(*) FROM pg_stat_activity WHERE datname=current_database() GROUP BY usename, state;"'
```

## SQL и таймауты

Запросы `internal/repository` параметризованы; динамические поля выбираются из фиксированного набора. Проверка кавычек и SQL-инъекций:

```sh
go test ./internal/repository -run TestProfileLoginUsesSQLParameters -v
POSTGRES_TEST_URL='postgres://kvmm_app:<пароль>@localhost:<порт>/<тестовая_база>?sslmode=disable' go test ./internal/repository -run TestPostgresPoolAndParameterizedSearchIntegration -v
```

Для `kvmm_app`: `statement_timeout=5s`, `lock_timeout=1s`. Мигратор использует отдельную роль. Значения рассчитаны с запасом относительно предполагаемой секунды на операцию и требуют проверки нагрузкой.

После перезапуска PostgreSQL применить диагностику и настройки роли, затем переподключить сервисы:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/enable-diagnostics.sql
```

На тестовой базе загрузить переменные приложения из `deploy/.env` и проверить таймауты:

```sh
set -a; . ./deploy/.env; set +a
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB"' < db/admin/check-statement-timeout.sql
```

Ожидается ошибка `statement timeout`. Для проверки блокировки выполнить одновременно в двух терминалах сначала `db/admin/check-lock-holder.sql` под администратором, затем `db/admin/check-lock-waiter.sql` под `kvmm_app`; ожидается `lock timeout`.

Первый терминал, только тестовая база:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/check-lock-holder.sql
```

Второй терминал, пока удерживается блокировка; сначала загрузить переменные приложения:

```sh
set -a; . ./deploy/.env; set +a
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB"' < db/admin/check-lock-waiter.sql
```

В соединении `kvmm_app` можно проверить `SELECT current_user;` и `SELECT has_schema_privilege(current_user, 'public', 'CREATE');`: ожидается `kvmm_app` и `false`. Ошибки таймаутов без специальной обработки возвращаются как HTTP 500 и попадают в лог приложения.

Проверка запрета изменения схемы в тестовой базе (ожидается `permission denied`):

```sh
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "BEGIN; CREATE TABLE public.check_permissions(id int); ROLLBACK;"'
```

## Диагностика

Включены `pg_stat_statements`, `auto_explain`, CSV-логи ошибок и запросов от 250 мс. Логи хранятся в `PGDATA/log`, ротация — ежедневно или при 10 МБ; старые файлы автоматически не удаляются. SQL и сообщения об ошибках могут содержать чувствительные данные.

250 мс — четверть предполагаемого бюджета операции в 1 с. Ротация ограничивает размер отдельного файла и упрощает ежедневный разбор; объём хранения нужно контролировать отдельно.

Создать медленный запрос и ошибку только в тестовой базе (переменные приложения загружены):

```sh
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "SELECT pg_sleep(0.35);"'
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "SELECT 10/0;"'
docker compose exec postgres sh -c 'grep -hE "duration:|plan:|division by zero" "$PGDATA"/log/*.csv | tail -20'
```

```sh
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT query, calls, total_exec_time FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 10;"'
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW log_destination; SHOW log_min_duration_statement; SHOW auto_explain.log_min_duration; SHOW log_rotation_age; SHOW log_rotation_size;"'
PG_LOG_DIR=$(mktemp -d)
docker compose cp postgres:/var/lib/postgresql/data/log/. "$PG_LOG_DIR/"
pgbadger -f csv -o "$PG_LOG_DIR/report.html" "$PG_LOG_DIR"/*.csv
```

Для отчёта нужны `pgbadger` и Perl-модуль `Text::CSV_XS`. Медленный запрос и ошибку запускать только на тестовой базе.

## Мониторинг

Grafana: `http://localhost:3000`, дашборд Nexly. HTTP RPS и метрики PostgreSQL собирает Prometheus; состояние exporter — `http://localhost:9090/targets`, подключение к базе — `pg_up=1`.

Запуск мониторинга: `docker compose up -d postgres-exporter prometheus grafana`.

Загрузку CPU, память и накопленный сетевой трафик контейнеров смотреть через `docker stats`:

```sh
docker stats --no-stream --format 'table {{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}\t{{.NetIO}}' kvmm-auth kvmm-backend kvmm-user kvmm-posts kvmm-community kvmm-onlineconf kvmm-postgres kvmm-frontend kvmm-nginx
```

`CPU %` — процент одного ядра, `MEM USAGE` — байты с единицами Docker, `NET I/O` — накопленные байты приёма / передачи; RPS в Grafana — запросы в секунду.

Проверка RPS и изменения сетевых счётчиков на локальном тестовом окружении:

```sh
seq 1 200 | xargs -P 4 -I {} curl -sS -o /dev/null -w '%{http_code}\n' 'http://localhost/api/communities/popular?limit=5' | sort | uniq -c
```

Ожидается 200 ответов с кодом 200. Метрики контейнеров доступны в Docker CLI, HTTP и PostgreSQL — в Grafana.
Повторить `docker stats` до и после нагрузки; одновременно наблюдать `pg_stat_activity` и график HTTP RPS. Сетевые счётчики показывают суммарный трафик с запуска контейнера.
