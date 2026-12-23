# PostgreSQL

PostgreSQL 16, Go/pgx, Docker Compose. Шесть сервисов по одному экземпляру работают с БД в общей Docker-сети: создают, читают, изменяют и удаляют данные профилей, постов, сообществ и чатов. Предполагаемое время пользовательской операции — до 1 с.

Конфигурация и скрипты БД находятся в `db/admin`, мониторинг — в `deploy`.

## Настройка

Порядок для новой пустой базы, команды выполняются из корня репозитория:

1. Создать `deploy/.env`, `deploy/.env.postgres` и `deploy/postgres-exporter.env` по соответствующим примерам. В первых двух файлах `POSTGRES_DB` должен совпадать. В `deploy/.env` указать `POSTGRES_APP_USER` и `POSTGRES_APP_PASSWORD`, в `deploy/.env.postgres` — административные `POSTGRES_USER` и `POSTGRES_PASSWORD`, в настройках экспортёра — пароль `kvmm_monitor`. Пароли в репозиторий не добавлять.

```sh
chmod 600 deploy/.env deploy/.env.postgres deploy/postgres-exporter.env
```

2. Запустить PostgreSQL и дождаться его готовности:

```sh
docker compose up -d --wait --no-deps postgres
```

3. Применить миграции административной ролью. Нужна установленная утилита `migrate`:

```sh
migrate -version
make -s migrate-up
```

Команда Makefile подключается к `127.0.0.1:5432` с данными из `deploy/.env.postgres`. При специальных символах в пароле необходимо передать корректный URL с percent-кодированием через `DATABASE_LOCAL_HOST_URL`.

4. Создать роли приложения и мониторинга после миграций и задать им пароли:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/application-role.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_app"'
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/monitoring-role.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_monitor"'
```

5. Включить диагностику и запустить сервисы:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/enable-diagnostics.sql
docker compose -f compose.yaml -f compose.local.yaml up -d --no-build
```

Для сервера вместо последней команды использовать `docker compose up -d --no-build`. Пароли ролей должны совпадать с настройками приложения и экспортёра. После миграций права на новые таблицы и последовательности выдаются отдельно.

Проверка API и подключений приложения:

```sh
curl -i 'http://localhost/api/communities/popular?limit=5'
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT usename, client_addr, state FROM pg_stat_activity WHERE datname=current_database() ORDER BY usename, client_addr;"'
```

На сервере использовать HTTPS-адрес сайта. Ожидаются HTTP 200 и подключения `kvmm_app`. Проверка отказа на `CREATE TABLE` выполняется на отдельной тестовой базе; [результаты проверки на чистой базе](startup_test.md).

Для существующей роли право блокировки сообщений при необходимости выдать отдельно:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/grant-message-lock.sql
```

`UPDATE (message_text)` требуется для блокировки сообщений при ответе и пересылке и разрешает изменение этого столбца. Перезапуск не нужен.

При переходе со старого окружения перенести `POSTGRES_USER` и `POSTGRES_PASSWORD` из `deploy/.env` в `deploy/.env.postgres`, удалить их из общего файла и пересоздать получавшие его контейнеры: `auth`, `relationship`, `community`, `onlineconf`, `posts`, `user`, `grafana`, `redis`. Тома сохраняются. Изменение env-файла не меняет пароль в существующей базе.

## Счётчики постов

Миграция 016 добавляет и заполняет счётчики лайков, комментариев и репостов. Триггеры обновляют их в транзакции изменения; для `kvmm_app` уже требуется право `UPDATE` на `post`. На время миграции блокируется запись в затронутые таблицы. Сначала применить миграции, затем обновить сервисы; при откате сначала вернуть прежние образы, затем откатить миграцию.


## Пул, сеть и таймауты

Пул — 4 соединения на сервис, ожидание — 2 с. `max_connections=40`: 24 для сервисов, 13 для миграций, мониторинга и администрирования с запасом, 3 зарезервированы PostgreSQL. При масштабировании расчёт нужно изменить.

`listen_addresses='*'` нужен для Docker-сети; порт хоста привязан к `127.0.0.1:5432`. PostgreSQL находится в отдельной сети `database` вместе с шестью сервисами и экспортёром. К этой сети имеют доступ Docker-хост и подключённые контейнеры; доступ к Docker позволяет подключить и другие контейнеры.

`pg_hba.conf` требует SCRAM: `kvmm` — администратор для локальных команд и миграций, `kvmm_app` и `kvmm_monitor` — доступ к базе `kvmm`; `kvmm_app` также может подключаться к отдельной тестовой базе `kvmm_test`. Администратору разрешён TCP-доступ ко всем базам для миграций и обслуживания. Диапазон IP оставлен широким, поскольку адреса Docker-сетей меняются; доступ ограничивают сеть, привязка порта и пароль. При других именах базы или администратора изменить `pg_hba.conf` до запуска. `main.conf` подключает `PGDATA/postgresql.conf` и `diagnostics.conf`; Compose задаёт `pg_hba.conf` отдельно.

Для `kvmm_app` заданы `statement_timeout=5s` и `lock_timeout=1s`: запас относительно предполагаемой секунды на операцию. Ошибка таймаута обычно возвращается как HTTP 500 и записывается в лог приложения. После перезапуска PostgreSQL применить расширение и настройки роли, затем переподключить сервисы:

[Результаты проверки таймаутов](timeout_test.md).

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/enable-diagnostics.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW max_connections; SHOW listen_addresses; SELECT line_number, type, database, user_name, address, auth_method, error FROM pg_hba_file_rules; SELECT usename, client_addr, state FROM pg_stat_activity WHERE datname=current_database();"'
```

Запросы `internal/repository` параметризованы, динамические поля выбираются из фиксированного набора. Проверка SQL и прав на блокировку в **отдельной тестовой БД**:

```sh
go test ./internal/repository -run TestProfileLoginUsesSQLParameters -v
POSTGRES_TEST_URL='postgres://kvmm_app:<пароль>@localhost:<порт>/kvmm_test?sslmode=disable' go test ./internal/repository -run 'TestPostgresPoolAndParameterizedSearchIntegration|TestMessageLocksAsApplicationRole' -v
```

Для проверки таймаутов и запрета DDL передать в окружение оболочки `POSTGRES_APP_USER` и `POSTGRES_APP_PASSWORD` тестовой базы. Не передавать продуктивные данные в тесты. Скрипт показывает значения таймаутов и ожидаемую ошибку `statement timeout`:

```sh
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB"' < db/admin/check-statement-timeout.sql
```

Для `lock timeout` запустить в разных терминалах первый и затем второй скрипт:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/check-lock-holder.sql
```

```sh
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB"' < db/admin/check-lock-waiter.sql
```

В соединении `kvmm_app` проверить `SELECT current_user;` и `CREATE TABLE public.check_permissions(id int);`: ожидаются `kvmm_app` и отказ в доступе.

## Диагностика

[Результаты проверки диагностики](diagnostics_test.md).

`pg_stat_statements` и `auto_explain` включены; ошибки и запросы от 250 мс пишутся в CSV. Порог — четверть предполагаемого времени операции. Логи в `PGDATA/log`, ротация — ежедневно или при 10 МБ для ограничения размера файла; старые файлы автоматически не удаляются. Логи могут содержать чувствительные данные.

В тестовой базе выполнить `SELECT pg_sleep(0.35);` и `SELECT 10/0;`, затем проверить журнал, статистику и создать отчёт установленным `pgbadger` с Perl-модулем `Text::CSV_XS`:

```sh
docker compose exec postgres sh -c 'grep -hE "duration:|plan:|division by zero" "$PGDATA"/log/*.csv | tail -20'
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT query, calls, total_exec_time FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 10;"'
PG_LOG_DIR=$(mktemp -d)
docker compose cp postgres:/var/lib/postgresql/data/log/. "$PG_LOG_DIR/"
pgbadger -f csv -o "$PG_LOG_DIR/report.html" "$PG_LOG_DIR"/*.csv
```

## Мониторинг

[Результаты проверки под нагрузкой](monitoring_test.md).

Запуск: `docker compose up -d postgres-exporter prometheus grafana`. Дашборд Nexly: `http://localhost:3000`; состояние экспортёра: `http://localhost:9090/targets`, подключение к БД: `pg_up=1`. RPS в Grafana измеряется в запросах/с.

CPU, память и накопленный сетевой трафик каждого контейнера — через `docker stats --no-stream`: `CPU %` — процент одного ядра, `MEM USAGE` — занятая память, `NET I/O` — байты приёма / передачи. Проверка нагрузки в локальном тестовом окружении:

```sh
seq 1 200 | xargs -P 4 -I {} curl -sS -o /dev/null -w '%{http_code}\n' 'http://localhost/api/communities/popular?limit=5' | sort | uniq -c
```

Ожидается 200 ответов `200`. Сравнить `docker stats` до и после нагрузки и наблюдать HTTP RPS и `pg_stat_activity` во время неё.

Проверять соединения во время выполнения запросов командой в отдельном терминале:

```sh
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT usename, client_addr, state, count(*) FROM pg_stat_activity WHERE datname=current_database() GROUP BY usename, client_addr, state ORDER BY usename, client_addr;"'
```
