WITH duplicate_reposts AS (
    SELECT id,
           ROW_NUMBER() OVER (
               PARTITION BY author_profile_id, repost_from
               ORDER BY created_at DESC, id DESC
           ) AS position
    FROM post
    WHERE author_profile_id IS NOT NULL
      AND repost_from IS NOT NULL
      AND deleted_at IS NULL
)
UPDATE post
SET deleted_at = CURRENT_TIMESTAMP,
    updated_at = CURRENT_TIMESTAMP
WHERE id IN (
    SELECT id
    FROM duplicate_reposts
    WHERE position > 1
);

CREATE UNIQUE INDEX post_active_profile_repost_unique
    ON post (author_profile_id, repost_from)
    WHERE deleted_at IS NULL
      AND author_profile_id IS NOT NULL
      AND repost_from IS NOT NULL;
