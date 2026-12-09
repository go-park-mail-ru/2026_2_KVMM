-- UPDATE на один столбец необходим для SELECT ... FOR UPDATE в запросах сообщений.
GRANT UPDATE (message_text) ON public.message TO kvmm_app;
