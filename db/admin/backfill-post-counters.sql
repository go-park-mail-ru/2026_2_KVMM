-- Повторный пересчёт после миграции 016. Запускать администратором через psql.
-- Во время пересчёта запись постов, лайков и комментариев блокируется.
\set ON_ERROR_STOP on
BEGIN;
LOCK TABLE public.post, public.profile_like, public.comment IN SHARE ROW EXCLUSIVE MODE;

WITH likes AS (
    SELECT post_id, count(*) AS total
    FROM public.profile_like WHERE deleted_at IS NULL GROUP BY post_id
), comments AS (
    SELECT post_id, count(*) AS total
    FROM public.comment WHERE deleted_at IS NULL GROUP BY post_id
), reposts AS (
    SELECT repost_from AS post_id, count(*) AS total
    FROM public.post WHERE repost_from IS NOT NULL AND deleted_at IS NULL GROUP BY repost_from
), counts AS (
    SELECT p.id,
           COALESCE(l.total, 0) AS likes,
           COALESCE(c.total, 0) AS comments,
           COALESCE(r.total, 0) AS reposts
    FROM public.post p
    LEFT JOIN likes l ON l.post_id = p.id
    LEFT JOIN comments c ON c.post_id = p.id
    LEFT JOIN reposts r ON r.post_id = p.id
)
UPDATE public.post AS p
SET likes_count = counts.likes,
    comments_count = counts.comments,
    reposts_count = counts.reposts
FROM counts
WHERE p.id = counts.id
  AND (p.likes_count, p.comments_count, p.reposts_count)
      IS DISTINCT FROM (counts.likes, counts.comments, counts.reposts);
COMMIT;
