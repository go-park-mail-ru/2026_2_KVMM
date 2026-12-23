BEGIN;
DROP TRIGGER post_like_counter ON public.profile_like;
DROP TRIGGER post_comment_counter ON public.comment;
DROP TRIGGER post_repost_counter ON public.post;
DROP FUNCTION public.sync_post_counter();
ALTER TABLE public.post DROP COLUMN likes_count, DROP COLUMN comments_count, DROP COLUMN reposts_count;
COMMIT;
