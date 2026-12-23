-- Применить в существующей базе после миграций от имени администратора.
GRANT SELECT, INSERT ON public.comment TO kvmm_app;
GRANT USAGE ON SEQUENCE public.comment_id_seq TO kvmm_app;
