# Проверка чистой базы и сервисной роли

На отдельной временной базе PostgreSQL 16 применены миграции и скрипты ролей и диагностики:

```text
1/u init
2/u seed
3/u seed_emoji_reaction
4/u onlineconf
5/u community_post_suggestions
6/u post_reposts
7/u profile_interests
8/u unique_active_reposts
9/u community_topics

 version | dirty
---------+-------
       9 | f
(1 row)
```

Интеграционный тест использовал HTTP-обработчик в процессе теста и реальное соединение с этой базой. Тест не запускал Docker Compose и не выполнял сетевой HTTP-запрос:

```text
=== RUN   TestCleanDatabaseApplicationAccess
current_user: kvmm_app
GET /api/communities/popular?limit=5: HTTP 200
CREATE TABLE: permission denied (SQLSTATE 42501)
--- PASS: TestCleanDatabaseApplicationAccess
```

Проверка повторяется на отдельной тестовой базе с применёнными миграциями и настроенной ролью:

```sh
POSTGRES_TEST_URL='postgres://kvmm_app:<пароль>@localhost:<порт>/kvmm_test?sslmode=disable' go test ./internal/handler/community -run TestCleanDatabaseApplicationAccess -count=1 -v
```

Дополнительно на уже работающем сервере сетевой запрос к `/api/communities/popular?limit=5` вернул HTTP 200, а `pg_stat_activity` показал подключения сервисов под `kvmm_app`. Это отдельная проверка существующего развёртывания, а не запуск с чистой базы.
