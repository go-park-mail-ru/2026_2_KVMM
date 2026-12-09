-- Только тестовая БД; запускать второй сессией от kvmm_app! пока первая держит блокировку.
SHOW lock_timeout;
SELECT count(*) FROM public.profile;
