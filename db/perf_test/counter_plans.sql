-- Выполнять на базе после миграции 016.
\set ON_ERROR_STOP on
\pset pager off
\timing on

\echo '=== Посты первой страницы ==='
SELECT uid, likes_count, comments_count, reposts_count
FROM post WHERE deleted_at IS NULL ORDER BY id DESC LIMIT 10;

SELECT ARRAY(SELECT id FROM post WHERE deleted_at IS NULL ORDER BY id DESC LIMIT 10)::text AS post_ids,
       COALESCE((SELECT id FROM profile WHERE nickname = :'viewer_login' AND deleted_at IS NULL), 0) AS viewer_id
\gset
\echo 'ID пользователя:' :viewer_id

\echo '=== Прежний подсчёт лайков ==='
EXPLAIN (ANALYZE, BUFFERS)
SELECT post_id, COUNT(*)::BIGINT, COALESCE(BOOL_OR(profile_id = :viewer_id), FALSE)
FROM profile_like WHERE post_id = ANY(:'post_ids'::bigint[]) AND deleted_at IS NULL GROUP BY post_id;

\echo '=== Прежний подсчёт комментариев ==='
EXPLAIN (ANALYZE, BUFFERS)
SELECT post_id, count(*) FROM comment
WHERE post_id = ANY(:'post_ids'::bigint[]) AND deleted_at IS NULL GROUP BY post_id;

\echo '=== Прежний подсчёт репостов ==='
EXPLAIN (ANALYZE, BUFFERS)
SELECT source.id, COUNT(repost.id)::BIGINT AS reposts_count,
       EXISTS (SELECT 1 FROM post own_repost WHERE own_repost.author_profile_id = :viewer_id
               AND own_repost.repost_from = source.id AND own_repost.deleted_at IS NULL) AS reposted_by_me
FROM post source LEFT JOIN post repost ON repost.repost_from = source.id AND repost.deleted_at IS NULL
WHERE source.id = ANY(:'post_ids'::bigint[]) GROUP BY source.id;

\echo '=== Текущее чтение страницы со счётчиками ==='
EXPLAIN (ANALYZE, BUFFERS)
SELECT id, uid, post_text, author_profile_id, author_community_id, repost_from,
       created_at, updated_at, deleted_at, likes_count, comments_count, reposts_count
FROM post WHERE deleted_at IS NULL ORDER BY id DESC LIMIT 11;

\echo '=== Текущая проверка лайков пользователя ==='
EXPLAIN (ANALYZE, BUFFERS)
SELECT post_id FROM profile_like WHERE post_id = ANY(:'post_ids'::bigint[])
AND profile_id = :viewer_id AND deleted_at IS NULL;

\echo '=== Текущая проверка репостов пользователя ==='
EXPLAIN (ANALYZE, BUFFERS)
SELECT repost_from FROM post WHERE repost_from = ANY(:'post_ids'::bigint[])
AND author_profile_id = :viewer_id AND deleted_at IS NULL;
