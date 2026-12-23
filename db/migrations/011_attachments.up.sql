CREATE TABLE attachment (
    media_id bigint PRIMARY KEY REFERENCES media(id),
    owner_profile_id bigint NOT NULL REFERENCES profile(id),
    file_name text NOT NULL,
    file_size bigint NOT NULL CHECK (file_size > 0 AND file_size <= 10485760),
    storage_name text NOT NULL UNIQUE,
    claimed boolean NOT NULL DEFAULT false
);
CREATE INDEX attachment_owner_idx ON attachment(owner_profile_id);
