-- Запускать через psql только на тестовом стенде после нагрузки.
-- Для второго плана требуется не менее 10 неудалённых постов.
\set ON_ERROR_STOP on

-- SQL и параметры соответствуют readFeedPostsByUUIDQuery в internal/repository/post.go.
-- Приложение передаёт limit+1: для страницы из 10 постов это 11.
PREPARE feed_plan (text, integer) AS
SELECT
    post.id,
    post.uid,
    post.post_text,
    post.author_profile_id,
    post.author_community_id,
    post.repost_from,
    post.created_at,
    post.updated_at,
    post.deleted_at,
    post.likes_count,
    post.comments_count,
    post.reposts_count
FROM post
WHERE post.deleted_at IS NULL
  AND ($1 = '' OR post.id < (
      SELECT id FROM post WHERE uid = NULLIF($1, '')::uuid
  ))
ORDER BY post.id DESC
LIMIT $2;

\echo 'Первая страница (пустой курсор)'
EXPLAIN (ANALYZE, BUFFERS) EXECUTE feed_plan('', 11);

-- Последний пост первой страницы используется как курсор следующей.
SELECT uid::text AS feed_cursor
FROM post
WHERE deleted_at IS NULL
ORDER BY id DESC
OFFSET 9 LIMIT 1
\gset

\echo 'Следующая страница (UUID-курсор)'
EXPLAIN (ANALYZE, BUFFERS) EXECUTE feed_plan(:'feed_cursor', 11);
DEALLOCATE feed_plan;

-- Статистика отдельных запросов ленты и других запросов в этой базе.
SELECT query, calls, total_exec_time, mean_exec_time, rows
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname=current_database())
ORDER BY total_exec_time DESC LIMIT 20;
