# PostgreSQL: окружение и сервисная роль

## Окружение

- PostgreSQL 16, Docker Compose; приложение и БД в одной Docker-сети.
- Приложение: Go, драйвер pgx/v5, пул pgxpool.
- Сервисы: auth, user, posts, community, onlineconf и backend; по одному экземпляру.
- Пул: `POSTGRES_POOL_MAX_CONNS=4` на сервис; ожидание соединения — `POSTGRES_POOL_ACQUIRE_TIMEOUT=2s`.
- Данные: профили, посты, сообщества, отношения, чаты и настройки OnlineConf.
- Время основных операций: до 1 секунды; предположение, измерения нужны.
- PostgreSQL опубликован на хосте через `127.0.0.1:5432`.

## Настройка

Сохранить резервную копию. Миграции выполняются административной ролью. Скрипт создаёт новую роль `kvmm_app` и не применяется повторно.

Из корня репозитория запустите от администратора в нужной БД:

```
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/application-role.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_app"'
```

Указать созданную роль и её пароль в `deploy/.env`:

```dotenv
POSTGRES_APP_USER=kvmm_app
POSTGRES_APP_PASSWORD=<пароль>
```

Пароль не хранить в репозитории. `POSTGRES_USER` и `POSTGRES_PASSWORD` используются для миграций. После создания роли пересобрать и перезапустить сервисы.

Права на новые таблицы и последовательности выдаются отдельными `GRANT` после миграций; автоматической выдачи нет. Проверить права `PUBLIC` и членство ролей.

## Проверка

На тестовой базе подключиться под `kvmm_app` и проверить:

- `SELECT current_user` возвращает `kvmm_app`;
- основные операции приложения работают;
- `CREATE TABLE` завершается отказом в доступе.

Проверка роли по TCP (переменные должны быть переданы контейнеру):

```
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "SELECT current_user, has_schema_privilege(current_user, '\''public'\'', '\''CREATE'\'') AS can_create;"'
```

Ожидается `kvmm_app` и `can_create = f`. Проверка подключений сервисов:

```
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT usename, application_name, state FROM pg_stat_activity WHERE datname = current_database();"'
```

## Пул и сетевой доступ

`max_connections=40`: 6 сервисов × 4 соединения = 24, резерв — 13 обычных и 3 зарезервированных PostgreSQL. Значения предполагаемые; при масштабировании пересчитать. Ожидание занятого пула — до 2 секунд или отмены контекста; выполнение SQL ограничивается отдельно.

PostgreSQL слушает `*` для Docker-сети, порт хоста привязан к `127.0.0.1`. `pg_hba.conf` требует SCRAM для TCP и сокетов. Перед применением проверить SCRAM-хеши существующих ролей; после применения `psql` требует пароль. Доступ ограничивают Docker-сеть и привязка порта.

```
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW max_connections; SHOW listen_addresses; SELECT line_number, type, address, auth_method, error FROM pg_hba_file_rules;"'
```

## Проверка параметризации SQL

Запросы `internal/repository` используют параметры pgx `$1`, `$2`. Динамические UPDATE в `profile.go` и `post.go` используют фиксированные имена столбцов; сортировка задана в SQL, лимиты и курсоры параметризованы. SQL-билдеры не используются. Ключи advisory lock передаются значениями параметров.

`TestProfileLoginUsesSQLParameters` проверяет обычный ввод, кавычку и `' OR 1=1 --`. Интеграционный тест создаёт профиль в одноразовой БД и проверяет поиск и ожидание пула.

Параллельные проверки выполняются только на тестовой БД. Для наблюдения за
соединениями во время нагрузки использовать запрос:

```sql
SELECT usename, state, count(*)
FROM pg_stat_activity
WHERE datname = current_database()
GROUP BY usename, state;
```

Команды интеграционной проверки (адрес должен указывать на одноразовую БД):

```
POSTGRES_TEST_URL='postgres://kvmm_app:<пароль>@localhost:<порт>/<тестовая_база>?sslmode=disable' \
  go test ./internal/repository -run TestPostgresPoolAndParameterizedSearchIntegration -v
```

## Таймауты и диагностика PostgreSQL

`kvmm_app`: `statement_timeout=5s`, `lock_timeout=1s`. При предполагаемом времени операции до 1 секунды запросу оставлен запас, ожидание блокировки ограничено секундой. Значения нужно уточнить по измерениям. Миграционная роль имеет отдельные настройки.

`main.conf` подключает конфигурацию кластера из PGDATA и `diagnostics.conf`; `pg_hba.conf` задаётся отдельно. Значения из `postgresql.auto.conf` проверять через `pg_settings`.

После резервного копирования и проверки SCRAM-паролей пересоздать PostgreSQL с новым Compose-конфигом, сохранив том `postgres_data`. Затем создать расширение и обновить настройки роли:

```
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/enable-diagnostics.sql
```

Пересоздать сервисы приложения, чтобы они открыли новые соединения с таймаутами.
Скрипт `application-role.sql` задаёт те же таймауты для новой роли.

```
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW config_file; SHOW hba_file; SHOW shared_preload_libraries; SHOW logging_collector; SHOW log_destination; SHOW log_min_duration_statement; SHOW auto_explain.log_min_duration;"'
```

Проверки выполнять только на отдельной тестовой БД. Загрузить `POSTGRES_APP_USER` и `POSTGRES_APP_PASSWORD` в shell. Ожидается `statement timeout`:

```
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB"' < db/admin/check-statement-timeout.sql
```

Для `lock_timeout` запустить в одном терминале держателя блокировки:

```
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/check-lock-holder.sql
```

Пока первая сессия удерживает блокировку, запустить во втором терминале:

```
docker compose exec -T -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -v ON_ERROR_STOP=1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB"' < db/admin/check-lock-waiter.sql
```

Ожидается `lock timeout`. Необработанные ошибки репозитория обычно возвращаются как HTTP 500 `internal_error` и пишутся в лог приложения.

CSV-логи: `PGDATA/log`, ротация ежедневно или при 10 МБ. Порог медленного запроса и `auto_explain` — 250 мс, четверть предполагаемого бюджета операции; планы без `ANALYZE`. Параметры не логируются, но SQL и ошибки могут содержать чувствительные данные. Старые файлы автоматически не удаляются.

Проверка статистики и путей логов:

```
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT query, calls, total_exec_time FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 10;"'
docker compose exec postgres sh -c 'cat "$PGDATA/current_logfiles"; ls -lh "$PGDATA/log"'
```

Для отчёта выполнить тестовый медленный запрос и ошибочный SQL, скопировать CSV
в защищённую временную папку и обработать установленным `pgbadger` с модулем
Perl `Text::CSV_XS`:

```
docker compose exec -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "SELECT pg_sleep(0.35);"'
docker compose exec -e POSTGRES_APP_USER -e POSTGRES_APP_PASSWORD postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "SELECT 10/0;"'
mkdir -p /tmp/kvmm-pg-logs
chmod 700 /tmp/kvmm-pg-logs
docker compose cp postgres:/var/lib/postgresql/data/log/. /tmp/kvmm-pg-logs/
pgbadger -f csv -o /tmp/kvmm-pgbadger.html /tmp/kvmm-pg-logs/*.csv
```
