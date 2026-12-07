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

Перед настройкой сохранить резервную копию БД. Миграции выполняются существующей административной ролью.
Скрипт предназначен для первоначального создания `kvmm_app` и останавливается, если роль уже существует.

Из корня репозитория запустите от администратора в нужной БД:

```sh
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/application-role.sql
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_app"'
```

Указать созданную роль и её пароль в `deploy/.env`:

```dotenv
POSTGRES_APP_USER=kvmm_app
POSTGRES_APP_PASSWORD=<пароль>
```

Пароль вводится интерактивно и не сохраняется в репозитории. `POSTGRES_USER` и `POSTGRES_PASSWORD` используются для PostgreSQL и миграций. После создания роли пересобрать и перезапустить сервисы приложения.

Права на новые таблицы и последовательности выдаются отдельными `GRANT` после миграций; автоматической выдачи нет. Проверить права `PUBLIC` и членство ролей.

## Проверка

На тестовой базе подключиться под `kvmm_app` и проверить:

- `SELECT current_user` возвращает `kvmm_app`;
- основные операции приложения работают;
- `CREATE TABLE` завершается отказом в доступе.

Проверка соединения через TCP в контейнере PostgreSQL (переменные приложения
должны быть переданы контейнеру при его создании):

```sh
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_APP_PASSWORD" psql -h 127.0.0.1 -U "$POSTGRES_APP_USER" -d "$POSTGRES_DB" -c "SELECT current_user, has_schema_privilege(current_user, '\''public'\'', '\''CREATE'\'') AS can_create;"'
```

Ожидается `kvmm_app` и `can_create = f`. Фактическое имя пользователя в пуле
сервиса можно проверить администратором через `pg_stat_activity`:

```sh
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT usename, application_name, state FROM pg_stat_activity WHERE datname = current_database();"'
```

## Пул и сетевой доступ

`max_connections=40`: шесть сервисов по 4 соединения = 24; резерв — 13 обычных
подключений для миграций, мониторинга и администрирования и 3 стандартных
зарезервированных подключения PostgreSQL. Значения — учебное предположение,
не результат нагрузочного теста. При масштабировании расчёт нужно обновить.
При занятом пуле запрос ожидает свободное соединение не более 2 секунд или до
отмены контекста. Это не таймаут выполнения SQL.

PostgreSQL слушает `*`, поскольку приложение подключается из Docker-сети;
порт хоста опубликован только на `127.0.0.1`. Правила `pg_hba.conf` требуют
SCRAM для Unix-сокетов и TCP. Ограничение источников TCP обеспечивается Docker-сетью
и публикацией порта, а не адресом `listen_addresses`. Для существующих ролей
до применения правил нужно проверить наличие SCRAM-хешей паролей. Новая
конфигурация применяется после пересоздания PostgreSQL; том с данными не удалять.
Все команды `psql` теперь требуют пароль, включая запуск из контейнера.

```sh
docker compose exec postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SHOW max_connections; SHOW listen_addresses; SELECT line_number, type, address, auth_method, error FROM pg_hba_file_rules;"'
```

## Проверка параметризации SQL

Запросы `internal/repository` передают значения через параметры pgx `$1`, `$2`.
Динамические UPDATE в `profile.go` и `post.go` составляются из фиксированных в
коде имён столбцов и номеров параметров; данные запроса в SQL-строку не вставляются.
Сортировка задана в SQL; лимиты и курсоры передаются параметрами. SQL-билдеры не
используются. `fmt.Sprintf` для ключей advisory lock формирует значение параметра,
а не SQL. Тест `TestProfileLoginUsesSQLParameters` проверяет обычную строку,
кавычку и `' OR 1=1 --` с pgxmock. Интеграционный тест
`TestPostgresPoolAndParameterizedSearchIntegration` запускается с `POSTGRES_TEST_URL`
на отдельной одноразовой базе с миграциями и ролью приложения; он создаёт тестовый
профиль и проверяет, что SQL-подобная строка не находит его.

Параллельные проверки выполняются только на тестовой БД. Для наблюдения за
соединениями во время нагрузки использовать запрос:

```sql
SELECT usename, state, count(*)
FROM pg_stat_activity
WHERE datname = current_database()
GROUP BY usename, state;
```

Команды интеграционной проверки (адрес должен указывать на одноразовую БД):

```sh
POSTGRES_TEST_URL='postgres://kvmm_app:<пароль>@localhost:<порт>/<тестовая_база>?sslmode=disable' \
  go test ./internal/repository -run TestPostgresPoolAndParameterizedSearchIntegration -v
```
