# PostgreSQL: окружение и сервисная роль

## Окружение

- PostgreSQL 16, Docker Compose; приложение и БД в одной Docker-сети.
- Приложение: Go, драйвер pgx/v5, пул pgxpool.
- Сервисы: auth, user, posts, community, onlineconf и backend; по одному экземпляру.
- Пул: до 10 соединений на сервис, всего до 60, без учёта миграций и администрирования.
- Данные: профили, посты, сообщества, отношения, чаты и настройки OnlineConf.
- Время основных операций: до 1 секунды; предположение, измерения нужны.
- PostgreSQL опубликован на хосте через `127.0.0.1:5432`.

## Настройка

Перед настройкой сохранить резервную копию БД. Миграции выполняются существующей административной ролью.
Скрипт предназначен для первоначального создания `kvmm_app` и останавливается, если роль уже существует.

Из корня репозитория запустите от администратора в нужной БД:

```sh
docker compose exec -T postgres sh -c 'psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB"' < db/admin/application-role.sql
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "\\password kvmm_app"'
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
docker compose exec postgres sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -c "SELECT usename, application_name, state FROM pg_stat_activity WHERE datname = current_database();"'
```
