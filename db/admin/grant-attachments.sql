-- Применить в существующей базе после миграции 011.
GRANT SELECT, INSERT ON public.attachment, public.post_media, public.message_media, public.comment_media TO kvmm_app;
GRANT UPDATE (claimed) ON public.attachment TO kvmm_app;
