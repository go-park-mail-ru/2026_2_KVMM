# Проверка диагностики PostgreSQL

проверка выполнена под ролью `kvmm_app` в отдельной базе `kvmm_test` на серверном экземпляре PostgreSQL 16.

```text
kvmm_test=> SELECT pg_sleep(0.35);
 pg_sleep
----------

(1 row)

kvmm_test=> SELECT 10/0;
ERROR: division by zero
```

Фрагмент CSV-журнала (служебные поля опущены):

```text
2026-12-09 15:00:59.274 UTC, kvmm_app, kvmm_test, LOG, 00000
duration: 351.482 ms  plan:
Query Text: SELECT pg_sleep(0.35);
Result  (cost=0.00..0.01 rows=1 width=4)

2026-12-09 15:00:59.275 UTC, kvmm_app, kvmm_test, LOG, 00000
 duration: 352.964 ms  statement: SELECT pg_sleep(0.35);

2026-12-09 15:01:04.951 UTC, kvmm_app, kvmm_test, ERROR, 22012
 division by zero
```

Показаны план `auto_explain`, медленный запрос и SQL-ошибка.

Модуль загружен, расширение создано в рабочей базе:

```text
shared_preload_libraries
---------------------------------
pg_stat_statements,auto_explain

CREATE EXTENSION
```

Фрагмент `pg_stat_statements` (длинный SQL-запрос сокращён):

```text
query                                               | calls | total_ms
----------------------------------------------------+-------+----------
SELECT pg_database_size($1)                         | 39213 | 67998.442
SELECT version()                                    | 19594 |   608.203
SELECT entry_id, profile_id, profile_uid, mode ... | 19468 |   559.647
```

Серверный отчёт pgBadger 13.2 сформирован по CSV-журналам:

```text
[========================>] Parsed 28537 bytes of 28537 (100.00%), queries: 3, events: 53
LOG: Ok, generating html report...
Отчёт: /tmp/tmp.aFBJSKrG3A/report.html
```
