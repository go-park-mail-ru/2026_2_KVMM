# Проверка таймаутов PostgreSQL

```text
kvmm_test=> SELECT current_user;
 current_user
--------------
 kvmm_app
(1 row)

kvmm_test=> SHOW statement_timeout;
 statement_timeout
-------------------
 5s
(1 row)

kvmm_test=> SHOW lock_timeout;
 lock_timeout
--------------
 1s
(1 row)

kvmm_test=> SELECT pg_sleep(6);
ERROR: canceling statement due to statement timeout
```

Первая сессия:

```text
kvmm_test=# BEGIN;
BEGIN

kvmm_test=*# LOCK TABLE public.profile IN ACCESS EXCLUSIVE MODE;
LOCK TABLE
```

Вторая сессия:

```text
kvmm_test=> SELECT current_user;
 current_user
--------------
 kvmm_app
(1 row)

kvmm_test=> SHOW lock_timeout;
 lock_timeout
--------------
 1s
(1 row)

kvmm_test=> SELECT count(*) FROM public.profile;
ERROR: canceling statement due to lock timeout
```

Проверка выполнена на отдельной тестовой базе. Долгий запрос прерван через 5 секунд, ожидание блокировки — через 1 секунду.