ALTER TABLE post
    ADD COLUMN repost_from BIGINT NULL,
    ADD CONSTRAINT post_repost_from_fk
        FOREIGN KEY (repost_from)
        REFERENCES post (id)
        ON UPDATE NO ACTION
        ON DELETE NO ACTION;
