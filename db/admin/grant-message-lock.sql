-- Права для блокировки, редактирования и удаления сообщений.
GRANT UPDATE (message_text, updated_at, deleted_at) ON public.message TO kvmm_app;
