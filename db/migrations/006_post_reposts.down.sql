ALTER TABLE post
    DROP CONSTRAINT IF EXISTS post_repost_from_fk,
    DROP COLUMN IF EXISTS repost_from;
