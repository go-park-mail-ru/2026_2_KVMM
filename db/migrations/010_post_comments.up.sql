CREATE INDEX comment_post_active_idx ON comment (post_id, id DESC) WHERE deleted_at IS NULL;
