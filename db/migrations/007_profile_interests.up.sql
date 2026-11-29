CREATE TABLE profile_interest (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    uid UUID NOT NULL DEFAULT gen_random_uuid(),
    profile_id BIGINT NOT NULL,
    interest_name TEXT NOT NULL
        CHECK (CHAR_LENGTH(interest_name) BETWEEN 1 AND 64),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMPTZ NULL,

    CONSTRAINT profile_interest_profile_fk
        FOREIGN KEY (profile_id)
        REFERENCES profile (id)
        ON UPDATE NO ACTION
        ON DELETE NO ACTION
);

CREATE UNIQUE INDEX profile_interest_uid_unique
    ON profile_interest (uid);

CREATE UNIQUE INDEX profile_interest_name_unique
    ON profile_interest (profile_id, LOWER(interest_name))
    WHERE deleted_at IS NULL;
