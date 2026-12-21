# ДЗ 4. Оптимизация ленты

## Стенд и сценарии

Основная сущность — пост. Тестируются создание `POST /api/posts/create` и чтение первой страницы `GET /api/feed?limit=10`. Приложение и PostgreSQL 16 работали в Docker на тестовой Ubuntu VM; Go-генератор запускался с Mac по HTTPS. Задержка включает сеть. Исходная схема до денормализации — [init.sql](init.sql).

[load.go](load.go) создаёт посты и измеряет чтение: записывает HTTP-статусы, RPS и задержки в JSON. Текст поста содержит метку прогона и 120 символов из букв и пробелов. [interactions](interactions/) регистрирует пользователей, ставит лайки и пишет комментарии `.` к первым 10 постам.

## Результаты

Через API создано **100 000 постов**: получено 100 000 ответов `201`, ошибок нет.

Тесты ленты: **10 000 запросов, 5 workers, лимит 20 RPS**. Задержка указана в миллисекундах.

| Замер | Успех / ошибки | Время, с | RPS | Среднее | p50 | p95 | p99 |
|---|---:|---:|---:|---:|---:|---:|---:|
| Создание 100 000 постов, 10 workers | 100 000 / 0 | 5000,796 | 19,997 | 32,435 | 17,970 | 100,466 | 134,216 |
| Лента до взаимодействий (лайки/комментарии) | 10 000 / 0 | 513,566 | 19,472 | 88,530 | 51,788 | 195,589 | 424,321 |
| После взаимодействий (лайки/комментарии), до денормализации | 10 000 / 0 | 506,531 | 19,742 | 91,052 | 71,533 | 190,806 | 278,400 |
| После денормализации с лайками и комментариями | 10 000 / 0 | 502,850 | 19,887 | 43,889 | 49,746 | 100,321 | 138,339 |

Отчёты: [создание](results/1797779386-create.json), [лента до взаимодействий](results/feed-before-actions-1797784644.json), [взаимодействия](results/interactions-1797785195.json), [до денормализации](results/feed-after-actions-1797788284.json), [после денормализации](results/feed-denormalized-1797793515.json).

## Денормализация

Ранее счётчики лайков, комментариев и репостов вычислялись отдельными запросами при чтении ленты. В [планах запросов](results/counter-plans.txt), снятых после миграции повторным запуском прежнего SQL, самое дорогое действие — подсчёт репостов: PostgreSQL просканировал **100 701 пост**, время выполнения — **278,506 мс**. Подсчёт лайков занял 22,459 мс, комментариев — 10,992 мс.

Миграция [016](../migrations/016_post_counters.up.sql) добавляет в `post` поля `likes_count`, `comments_count`, `reposts_count` и заполняет их по существующим данным. Триггеры обновляют счётчики в транзакции изменения взаимодействий. При чтении числа берутся из поста; признаки личного лайка и репоста проверяются отдельными запросами по индексам. В снятом плане чтение страницы со счётчиками заняло 0,080 мс.

После денормализации средняя задержка ленты снизилась с **91,052 до 43,889 мс** (−51,8%), p95 — с **190,806 до 100,321 мс** (−47,4%). Замеры выполнены при лимите 20 RPS. Планы получены после миграции последовательным запуском прежнего и текущего SQL.

## Воспроизведение

Сохраните SQL для планов и перейдите на версию до денормализации:

```sh
cp db/perf_test/counter_plans.sql /tmp/kvmm-counter-plans.sql
git switch --detach f3409a5
```

Настройте `.env`-файлы, PostgreSQL, миграции и роли, затем запустите сервисы по [инструкции настройки БД](../admin/README.md). На этой версии миграции заканчиваются `015`. Для локальной сборки фронтенда нужен соседний репозиторий `FRONT_2026_2_KVMM`. Исходную схему `init.sql` используйте как справку: не импортируйте её поверх базы с теми же миграциями.

Команды ниже выполняются из корня проекта. В исторических коммитах `f3409a5` и `0c76f92` каталог ещё находился в корне: при запуске на этих версиях замените `db/perf_test` на `perf_test` во всех командах и путях.

### 1. Создать тестового пользователя

```sh
export PERF_BASE_URL=http://127.0.0.1
export PERF_LOGIN="bench$(date +%s)"
export PERF_PASSWORD="${PERF_LOGIN}pass1"
export PERF_RUN_ID="run$(date +%s)"
mkdir -p db/perf_test/results

curl -fsS -X POST "$PERF_BASE_URL/api/auth/register" \
  -H 'Content-Type: application/json' \
  --data "{\"nickname\":\"$PERF_LOGIN\",\"password\":\"$PERF_PASSWORD\",\"confirm_password\":\"$PERF_PASSWORD\",\"privacy_policy_allowed\":true}"
```

Пароль и аккаунты `loadtest{N}` предсказуемы и предназначены только для тестов.

### 2. Создать посты и измерить ленту

```sh
go run ./db/perf_test create --base-url "$PERF_BASE_URL" \
  --run-id "$PERF_RUN_ID" --count 100000 --workers 10 --rate 20 \
  --output "db/perf_test/results/${PERF_RUN_ID}-create.json" --ack-test-database

go run ./db/perf_test read --base-url "$PERF_BASE_URL" \
  --run-id "${PERF_RUN_ID}before" --count 10000 --workers 5 --rate 20 \
  --output "db/perf_test/results/${PERF_RUN_ID}-before.json" --ack-test-database
```

Проверить количество созданных постов на машине с PostgreSQL:

```sh
docker compose exec -T -e PERF_RUN_ID postgres sh -c \
  'PGPASSWORD="$POSTGRES_PASSWORD" psql -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v run_id="$PERF_RUN_ID"' \
  < db/perf_test/count.sql
```

### 3. Добавить взаимодействия и повторить чтение

```sh
go run ./db/perf_test/interactions --base-url "$PERF_BASE_URL" \
  --count 10000 --start 1 --workers 5 --rate 20 --read-count 0 \
  --output "db/perf_test/results/${PERF_RUN_ID}-interactions.json" --ack-test-database

go run ./db/perf_test read --base-url "$PERF_BASE_URL" \
  --run-id "${PERF_RUN_ID}after" --count 10000 --workers 5 --rate 20 \
  --output "db/perf_test/results/${PERF_RUN_ID}-after.json" --ack-test-database
```

Для повторного прогона используйте свободный диапазон `--start` и новое имя файла.

### 4. Применить денормализацию и измерить чтение

На том же тестовом стенде перейдите на версию с денормализацией, примените миграцию и обновите сервис:

```sh
git switch --detach 0c76f92
make -s migrate-up
docker compose -f compose.yaml -f compose.local.yaml up -d --no-deps --build posts

go run ./db/perf_test read --base-url "$PERF_BASE_URL" \
  --run-id "${PERF_RUN_ID}denorm" --count 10000 --workers 5 --rate 20 \
  --output "db/perf_test/results/${PERF_RUN_ID}-denorm.json" --ack-test-database
```

### 5. Снять планы запросов

После миграции, на машине с PostgreSQL:

```sh
docker compose exec -T -e PERF_LOGIN postgres sh -c \
  'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v viewer_login="$PERF_LOGIN"' \
  < /tmp/kvmm-counter-plans.sql | tee "db/perf_test/results/${PERF_RUN_ID}-plans.txt"
```