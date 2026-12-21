-- psql -v run_id=RUN_ID -f db/perf_test/count.sql
SELECT count(*) AS created_posts
FROM public.post
WHERE deleted_at IS NULL AND post_text LIKE ('perf' || :'run_id' || ' %');
