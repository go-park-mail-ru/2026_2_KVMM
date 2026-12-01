CREATE TABLE community_topic (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    uid UUID NOT NULL DEFAULT gen_random_uuid(),
    community_id BIGINT NOT NULL,
    topic_name TEXT NOT NULL
        CHECK (CHAR_LENGTH(topic_name) BETWEEN 1 AND 64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ NULL,

    CONSTRAINT community_topic_community_fk
        FOREIGN KEY (community_id)
        REFERENCES community (id)
        ON UPDATE NO ACTION
        ON DELETE NO ACTION
);

CREATE UNIQUE INDEX community_topic_uid_unique
    ON community_topic (uid);

CREATE UNIQUE INDEX community_topic_name_unique
    ON community_topic (community_id, LOWER(topic_name))
    WHERE deleted_at IS NULL;
