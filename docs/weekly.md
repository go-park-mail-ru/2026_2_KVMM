# Настройки, приватность и знакомство недели

## Запуск

На уже подготовленном локальном стенде откройте [настройки](http://localhost:8088/settings), [друзей](http://localhost:8088/friends) и [OnlineConf](http://localhost:8088/onlineconf/). Доступ к последнему требует прав администратора. Пароли в документации не хранятся.

Для другого локального окружения используйте обычные окружение и Compose из README. На базе с миграциями 001–012 сделайте резервную копию. Примените только новую `db/migrations/013_weekly.up.sql` в транзакции от владельца схемы. Существующей роли kvmm_app миграция выдаёт необходимые права. При создании новой роли после миграций используйте обновлённый `db/admin/application-role.sql`. Если ведётся журнал миграций, применяйте через принятый в проекте мигратор. Не применяйте дважды. Down удаляет данные новых функций и предназначен для тестовой базы.

```sh
# Для локальной базы без журнала миграций, из back
docker compose exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" psql -X -1 -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" -f -' < db/migrations/013_weekly.up.sql
# В front
npm ci
npm run lint
npm run build
# В back при подготовленных локальных env и конфигурации
docker compose -f compose.yaml -f compose.local.yaml up -d --build
```

Существующий nginx уже проксирует `/api/profile/` в user. Обновляйте user, backend, posts и community вместе, так как все четыре формируют пользовательские карточки. На текущем стенде дополнительный локальный override монтирует dist. Его команда после сборки образа `docker build -t nexly-winter-backend:local .` из back

```sh
docker compose -p nexly-winter -f compose.yaml -f compose.local.yaml -f ../.kvmm-winter/compose.yaml up -d --no-build --no-deps --force-recreate user posts backend community
```

## OnlineConf

[Тела запросов для создания ключей](weekly-onlineconf.json) — по одному объекту на POST /api/onlineconf/admin/entries с обычной сессией администратора и X-CSRF-Token. Пропускайте уже существующие записи. На текущем локальном стенде ключи добавлены. Пользовательский сервис получает снимки через существующий репозиторий OnlineConf каждые 15 секунд и использует общую функцию процентной раскатки. Сервис posts отдаёт персональные frontend-флаги в runtime. Для парной игры флаг нужен обоим. Выключение раздела не сбрасывает приватность. При выключении знакомств новые пары не создаются, начатые диалоги и история сохраняются, выход и блокировка остаются доступны. На новом окружении сначала заведите ключи и только затем включите раскатку.

| Флаг | Назначение |
|---|---|
| frontend.setting | Категории настроек и запись значений. Выход из аккаунта остаётся |
| frontend.snow_enabled | Ранее существующий флаг. Итоговое значение равно флагу И личному seasonal_effects |
| frontend.weekly_match_enabled | Участие, запросы, новые предложения |
| frontend.weekly_match_daily_challenges_enabled | Задания и ежедневные игры |
| frontend.weekly_match_final_game_enabled | Финальная игра |
| frontend.profile_interests_enabled | Справочник, чтение и изменение интересов, подбор |
| frontend.profile_privacy_settings_enabled | Изменение видимости |

| Числовой конфиг | По умолчанию | Допустимо |
|---|---:|---:|
| user.weekly_match_duration_days | 7 | 1–7 |
| user.weekly_match_offer_ttl_hours | 24 | 1–24 |
| user.weekly_match_max_offers_per_week | 3 | 1–3 |
| user.weekly_match_rematch_cooldown_hours | 12 | 1–168 |
| user.weekly_match_repeat_pair_cooldown_days | 90 | 7–365 |
| user.weekly_match_final_question_count | 10 | 1–30 |
| user.weekly_match_final_completion_hours | 72 | 1–168 |
| user.weekly_match_correct_answer_xp | 5 | 0–500 |
| user.weekly_match_daily_challenge_xp | 10 | 0–500 |
| user.weekly_match_minigame_xp | 15 | 0–500 |
| user.weekly_match_final_completion_xp | 30 | 0–500 |

При неверном числе используется значение по умолчанию. Сроки и вопросы уже созданной сессии фиксированы, начисления не пересчитываются задним числом.

## Контракт

[OpenAPI](weekly-api.yaml). Сессия определяется на сервере. Изменения требуют X-CSRF-Token из /api/auth/me. UUID профиля из тела не используется для авторизации. Ответы персональные и не кешируются сервис-воркером.

* GET /api/profile/settings возвращает настройки, список доступных интересов и свои блокировки. PATCH /api/profile/settings/{general,privacy,notifications,matching} принимает изменённые поля одной секции. Например `{"seasonal_effects":false}`.
* Прежние POST /api/profile/interests, DELETE /api/profile/interests/{uid}, GET /api/profiles/{uid}/interests работают с теми же записями. У профиля и списка интересов параметр preview=friend или preview=public действует только для владельца.
* GET /api/profile/weekly возвращает текущую карточку и до 50 последних завершённых знакомств с чатом. Параметр id открывает конкретное своё знакомство. POST на тот же путь возвращает новое состояние.
* Для ручного подбора отправьте `{"action":"request"}`. Для решений укажите id знакомства и action из accept, decline, cancel, finish, friend, block, report. Для report укажите reason до 500 символов. Для unblock укажите публичный UUID заблокированного аккаунта.
* Для task, start, submit нужен round. Номер дня от 1 до 7 обозначает совместное задание или короткую игру, 0 обозначает финал. При submit передайте guess и answers. Пример для мини-игры — `{"id":"<uuid>","action":"submit","round":1,"guess":false,"answers":[2]}`.
* Вопросы и варианты фиксируются при первом start. Роли в короткой игре реализованы симметрично. Сначала оба отвечают за себя, затем оба угадывают. Сервер принимает этап целиком, один раз. До подтверждения черновик остаётся в sessionStorage текущей вкладки. После двух этапов reveal содержит свой ответ, ответ партнёра, свой прогноз и прогноз партнёра. Ноль обозначает пропуск. Такие сравнения не входят в знаменатель. В обычный чат системные сообщения не вставляются.

## Подбор и состояния

Worker сервиса user запускается каждые 15 секунд. Один обработчик удерживает транзакционную advisory-блокировку. SQL выбирает до 128 готовых участников с блокировкой строк, за проход проверяется до восьми инициаторов. Исключаются отсутствующая или недопустимая дата рождения, удалённые профили, пауза, неподходящая частота, текущая пара, блокировки, принятые связи и недавние встречи. Проверка 18–120 лет основана на заполненной пользователем дате рождения. Это не верификация личности. Лимит составляет три предложения за скользящие семь суток и одно начатое знакомство за семь суток.

Рейтинг складывается из предпочтений обеих сторон. Коэффициент Жаккара при пустом объединении равен нулю. Режим сходства дополнительно учитывает число общих интересов, смешанный предпочитает частичное пересечение, сюрприз уменьшает вес сходства. Совпадающие цель, темп, время ожидания и недавняя активность влияют на порядок. В карточке видны лишь общие публичные интересы. Если пары нет, заявка остаётся в очереди.

```mermaid
stateDiagram-v2
  [*] --> pending
  pending --> declined: отказ или пауза
  pending --> expired: истекло предложение
  pending --> active: два согласия и один чат
  active --> final: окончание периода
  active --> cancelled: выход или блокировка
  final --> cancelled: выход или блокировка
  final --> completed: решение или срок
  completed --> [*]
```

Подбор сохраняет двух разных участников в одной транзакции. Частичный уникальный индекс резервирует один слот на профиль до закрытия, включая финал. Чат создаётся или переиспользуется под той же блокировкой пары, что и обычный чат. Временное право действует только в этом диалоге до ends_at. Обычная дружба возникает при двух согласиях или раньше через обычные заявки. Нет автоматического удаления дружбы и сообщений.

Огонёк учитывает 24-часовые интервалы от started_at. Триггер обрабатывает сообщения после вставки внутри транзакции, без чтения текста. Удалённое до второго ответа сообщение не считается. Уже записанный день не отзывается. Уникальность пары и номера дня защищает от дублирования. Игра и задание необязательны. Журнал XP использует один ключ на совместное задание и один на раунд игры с суммой наград за завершение и совпадения.

## Данные и зависимости

```mermaid
erDiagram
  profile ||--o| profile_settings : general
  profile ||--o| profile_privacy : privacy
  profile ||--o| notification_settings : alerts
  profile ||--o| matching_settings : preferences
  profile ||--o{ profile_interest : selects
  interest ||--o{ profile_interest : name
  profile ||--o{ profile_block : owner_target
  profile ||--o{ profile_relationship : friendship
  profile ||--o{ weekly_match_member : participates
  weekly_match ||--|{ weekly_match_member : two
  chat o|--o{ weekly_match : reused
  chat ||--|{ chat_profile : participants
  profile ||--o{ chat_profile : joins
  chat ||--o{ message : messages
  weekly_match ||--o{ weekly_match_activity : days
  weekly_match ||--o{ weekly_match_xp : rewards
  weekly_match_member ||--o{ weekly_task : marks
  weekly_match_member ||--o| weekly_report : files
  weekly_match ||--o{ weekly_question : snapshot
  weekly_question ||--|{ weekly_option : choices
  weekly_match_member ||--o{ weekly_answer : confirms
  weekly_question ||--o{ weekly_answer : receives
  weekly_option o|--o{ weekly_answer : selected
```

| Отношение | Определитель и зависящие данные |
|---|---|
| profile_settings, profile_privacy, notification_settings, matching_settings | profile_id определяет каждую настройку и служебные даты своего раздела |
| interest | name определяет доступность в общем справочнике. Произвольный интерес не публикуется в справочнике |
| profile_interest | Существующие id и uid определяют выбор. Для активных записей уникальны профиль и имя без учёта регистра |
| profile_block | Пара владелец, цель определяет сам факт блокировки |
| weekly_match | UUID определяет состояние, чат и сроки |
| weekly_match_member | Знакомство и профиль определяют принятие, резерв и решение о дружбе |
| weekly_report | Знакомство и заявитель определяют текст, время подачи и рассмотрения |
| weekly_match_activity, weekly_match_xp | Знакомство и номер дня определяют дату достижения. Знакомство и ключ события определяют XP |
| weekly_task | Знакомство, участник и день задают отметку |
| weekly_question | Знакомство, раунд и позиция определяют текст. Альтернативный ключ — знакомство и текст |
| weekly_option | Ключ вопроса и номер выбора определяют подпись |
| weekly_answer | Ключ вопроса, участник и этап определяют номер выбора или пропуск |

Жалобы сохраняются в weekly_report. Для обработки модератор с доступом к БД выбирает записи с reviewed_at IS NULL, проверяет пару по match_id и после рассмотрения заполняет reviewed_at. Приложение не даёт пользователям менять этот признак.

## Демонстрация

1. В двух разных браузерных профилях войдите в два тестовых аккаунта с заполненной датой рождения, 18+, без дружбы, блокировки и прошлого знакомства. Для предсказуемого демо используйте отдельное окружение с двумя добровольными участниками.
2. У первого выключите снег в основных настройках и обновите страницу. У второго он сохранится. Отключение frontend.snow_enabled скрывает переключатель и эффекты у обоих. После возврата флага личный выбор сохраняется.
3. Выберите общие интересы. Скройте дату рождения и интересы от посторонних. Проверьте предпросмотр. Ограничьте сообщения и заявки. Включите участие и игры. Для ручного режима нажмите «Запросить подбор» у обоих в разделе друзей.
4. После прохода worker примите предложение сначала с одного аккаунта. Чат ещё не появляется. Подтвердите со второго. Обменяйтесь сообщениями, выполните задание и пройдите короткую игру. Убедитесь, что дружбы нет.
5. Через семь суток откройте финал. Для ускоренной демонстрации используйте интеграционный тест на отдельной БД. Он переносит временные границы лишь у созданных им тестовых пар. В продуктовом API перемотки нет.
6. Пройдите оба этапа, пропустите один вопрос, сравните результаты и согласитесь на дружбу с двух сторон. Откройте итоги из истории.

## Проверки и границы

Локальный прогон 15 декабря 2026 года

* Итоговые `go test -p 3 ./...` и `go vet -p 4 ./...` прошли. Промежуточный запуск во время правок упал на импорте и был повторён после сборки.
* TestWeeklyPostgres и TestStreakAndBank отдельно прошли в Linux с PostgreSQL 16 на копии локальной БД. Проверены up, затем down и up в отменяемой транзакции. Во втором прогоне количество профилей до и после равно 25.
* `npm run lint`, `npm run build` с проверкой TypeScript и `git diff --check` в двух репозиториях прошли. Webpack предупредил о размере основного набора ресурсов, существующей картинки сообщества и возможной оптимизации.
* После запуска нового образа 10 GET с сессией через локальный nginx вернули 200. Проверены настройки, знакомство, интересы, профиль, популярные авторы, runtime, чаты, лента, сообщества и друзья. Карточка активной недели и результат мини-игры сохранились.
* В браузере проверены виджет ленты, страница друзей, активная карточка, переход к форме, публичный предпросмотр, выключение снега и сохранение после перезагрузки. Снег возвращён в исходное состояние. Были проверены несколько ширин в тёмной теме. Полный цикл с переключением двух браузеров, все экраны светлой темы и физические устройства отдельно не тестировались.

Тест TestWeeklyPostgres проверяет выключенное по умолчанию участие, исключение несовершеннолетних и заблокированных, повторные запуски планировщика, чужой UUID, конкурентное принятие, временное разрешение и его отзыв, удалённые сообщения, повторные начисления, этапы игры, результат с пропуском, дружбу, отказы, сроки, отмену и выключение флага. Внутри этого же теста verifyVisibility проверяет проекцию профиля, автора публикации и интересов от трёх лиц. TestStreakAndBank проверяет пропущенные дни, структуру банка и базовый рейтинг.

`go test ./...` запускает обычные тесты. Для интеграционных задайте WEEKLY_TEST_URL с подключением к одноразовой базе с именем weekly_test_* после 013 и выполните `go test -count=1 -v ./internal/social`. Тест меняет состояние тестовой очереди и создаёт фикстуры, поэтому не запускайте его на общей базе. В front используйте `npm run lint` и `npm run build`.

Есть уведомления внутри страницы о сообщениях и знакомствах, индикатор заявок, без внешнего push. Реакции, комментарии, репосты и события сообществ сохраняют выбор до подключения источника уведомлений. Устройства сохраняют прежний выход на этом устройстве. Статус присутствия и время последнего посещения не публикуются. Язык интерфейса русский. Часовой пояс применяется к срокам знакомства. Публичная публикация итогов не реализована.

## Файлы в двух репозиториях

### Backend

- Изменён `cmd/community/main.go`
- Изменён `cmd/posts/main.go`
- Изменён `cmd/server/main.go`
- Изменён `cmd/user/main.go`
- Изменён `db/admin/application-role.sql`
- Изменён `internal/handler/chat/handler.go`
- Изменён `internal/handler/chat/websocket.go`
- Изменён `internal/handler/relationship/handler.go`
- Изменён `internal/postsconfig/cache.go`
- Изменён `internal/postsconfig/cache_test.go`
- Изменён `internal/repository/chat.go`
- Изменён `internal/repository/message.go`
- Изменён `internal/repository/relationship.go`
- Изменён `internal/usecase/profile/usecase.go`
- Добавлен `db/migrations/013_weekly.down.sql`
- Добавлен `db/migrations/013_weekly.up.sql`
- Добавлен `docs/weekly-api.yaml`
- Добавлен `docs/weekly-onlineconf.json`
- Добавлен `docs/weekly.md`
- Добавлен `internal/repository/weekly.go`
- Добавлен `internal/social/games.go`
- Добавлен `internal/social/match.go`
- Добавлен `internal/social/privacy.go`
- Добавлен `internal/social/privacy_test.go`
- Добавлен `internal/social/questions.txt`
- Добавлен `internal/social/queue.go`
- Добавлен `internal/social/service.go`
- Добавлен `internal/social/social_test.go`
- Добавлен `internal/social/view.go`

### Frontend

- Изменён `src/components/ProfileCard/ProfileCard.ts`
- Изменён `src/components/ProfileEditor/ProfileEditor.ts`
- Изменён `src/components/Sidebar/Sidebar.ts`
- Изменён `src/index.ts`
- Изменён `src/modules/api.ts`
- Изменён `src/modules/people.ts`
- Изменён `src/modules/postRuntime.ts`
- Изменён `src/modules/theme.ts`
- Изменён `src/pages/ChatsPage/ChatsPage.ts`
- Изменён `src/pages/ConversationPage/ConversationPage.ts`
- Изменён `src/pages/FeedPage/FeedPage.ts`
- Изменён `src/pages/FriendsPage/FriendsPage.ts`
- Изменён `src/pages/SettingsPage/SettingsPage.ts`
- Изменён `src/pages/UserPage/UserPage.ts`
- Изменён `src/sw/sw.ts`
- Добавлен `src/components/Weekly.ts`
- Добавлен `src/modules/social.ts`
- Добавлен `src/pages/SettingsPage/Preferences.ts`
- Добавлен `src/styles/social.scss`
