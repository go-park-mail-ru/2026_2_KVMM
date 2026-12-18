-- Права нужны для редактирования и удаления сообщений в существующих базах.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'kvmm_app') THEN
        GRANT UPDATE (message_text, updated_at, deleted_at) ON public.message TO kvmm_app;
    END IF;
END $$;
