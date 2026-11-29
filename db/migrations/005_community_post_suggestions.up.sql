ALTER TABLE post
    ADD COLUMN suggested_community_id BIGINT NULL,
    ADD COLUMN suggestion_status TEXT NULL,
    ADD CONSTRAINT post_suggested_community_fk
        FOREIGN KEY (suggested_community_id)
        REFERENCES community (id)
        ON UPDATE NO ACTION
        ON DELETE NO ACTION,
    ADD CONSTRAINT post_suggestion_status_check
        CHECK (suggestion_status IS NULL OR suggestion_status IN ('pending', 'approved')),
    ADD CONSTRAINT post_suggestion_check
        CHECK (
            (suggested_community_id IS NULL AND suggestion_status IS NULL)
            OR (
                suggested_community_id IS NOT NULL
                AND suggestion_status IS NOT NULL
                AND author_profile_id IS NOT NULL
            )
        );
