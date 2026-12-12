-- Только тестовая БД; запускать первой сессией от администратора
BEGIN;
LOCK TABLE public.profile IN ACCESS EXCLUSIVE MODE;
SELECT pg_sleep(10);
ROLLBACK;
