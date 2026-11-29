ALTER TABLE post
    DROP CONSTRAINT IF EXISTS post_suggestion_check,
    DROP CONSTRAINT IF EXISTS post_suggestion_status_check,
    DROP CONSTRAINT IF EXISTS post_suggested_community_fk,
    DROP COLUMN IF EXISTS suggestion_status,
    DROP COLUMN IF EXISTS suggested_community_id;
