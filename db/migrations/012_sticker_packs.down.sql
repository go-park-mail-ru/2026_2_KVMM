DROP TABLE profile_sticker_pack;
ALTER TABLE sticker DROP CONSTRAINT sticker_pack_fk;
DROP INDEX sticker_uid_unique;
ALTER TABLE sticker DROP COLUMN position, DROP COLUMN uid;
DROP TABLE sticker_pack;
