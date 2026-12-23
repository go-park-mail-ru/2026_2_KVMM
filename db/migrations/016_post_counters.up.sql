BEGIN;
ALTER TABLE public.post
    ADD COLUMN likes_count BIGINT NOT NULL DEFAULT 0 CHECK (likes_count >= 0),
    ADD COLUMN comments_count BIGINT NOT NULL DEFAULT 0 CHECK (comments_count >= 0),
    ADD COLUMN reposts_count BIGINT NOT NULL DEFAULT 0 CHECK (reposts_count >= 0);
LOCK TABLE public.profile_like, public.comment IN SHARE ROW EXCLUSIVE MODE;

UPDATE public.post AS p SET likes_count = counts.total
FROM (SELECT post_id, count(*) AS total FROM public.profile_like WHERE deleted_at IS NULL GROUP BY post_id) AS counts
WHERE p.id = counts.post_id;
UPDATE public.post AS p SET comments_count = counts.total
FROM (SELECT post_id, count(*) AS total FROM public.comment WHERE deleted_at IS NULL GROUP BY post_id) AS counts
WHERE p.id = counts.post_id;
UPDATE public.post AS p SET reposts_count = counts.total
FROM (SELECT repost_from, count(*) AS total FROM public.post WHERE repost_from IS NOT NULL AND deleted_at IS NULL GROUP BY repost_from) AS counts
WHERE p.id = counts.repost_from;

-- Триггеры работают в транзакции изменения и учитывают мягкое удаление
CREATE FUNCTION public.sync_post_counter() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    old_post_id bigint;
    new_post_id bigint;
BEGIN
    IF TG_OP <> 'INSERT' AND OLD.deleted_at IS NULL THEN
        IF TG_TABLE_NAME = 'post' THEN old_post_id := OLD.repost_from;
        ELSE old_post_id := OLD.post_id; END IF;
    END IF;
    IF TG_OP <> 'DELETE' AND NEW.deleted_at IS NULL THEN
        IF TG_TABLE_NAME = 'post' THEN new_post_id := NEW.repost_from;
        ELSE new_post_id := NEW.post_id; END IF;
    END IF;
    IF old_post_id IS NOT DISTINCT FROM new_post_id THEN RETURN NULL; END IF;
    IF old_post_id IS NOT NULL THEN
        EXECUTE format('UPDATE public.post SET %1$I = %1$I - 1 WHERE id = $1', TG_ARGV[0]) USING old_post_id;
    END IF;
    IF new_post_id IS NOT NULL THEN
        EXECUTE format('UPDATE public.post SET %1$I = %1$I + 1 WHERE id = $1', TG_ARGV[0]) USING new_post_id;
    END IF;
    RETURN NULL;
END $$;

CREATE TRIGGER post_like_counter AFTER INSERT OR DELETE OR UPDATE OF post_id, deleted_at ON public.profile_like
FOR EACH ROW EXECUTE FUNCTION public.sync_post_counter('likes_count');
CREATE TRIGGER post_comment_counter AFTER INSERT OR DELETE OR UPDATE OF post_id, deleted_at ON public.comment
FOR EACH ROW EXECUTE FUNCTION public.sync_post_counter('comments_count');
CREATE TRIGGER post_repost_counter AFTER INSERT OR DELETE OR UPDATE OF repost_from, deleted_at ON public.post
FOR EACH ROW EXECUTE FUNCTION public.sync_post_counter('reposts_count');
COMMIT;
