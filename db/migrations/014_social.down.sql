-- Откат удаляет данные полей response, saved_post_id и saved_owner_id.
-- Значения choice=5 несовместимы со схемой 013 и должны быть обработаны заранее.
BEGIN;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM weekly_option WHERE choice = 5) THEN
        RAISE EXCEPTION 'Cannot revert migration 014: weekly_option contains choice = 5';
    END IF;
END $$;

ALTER TABLE weekly_option DROP CONSTRAINT weekly_option_choice_check;
ALTER TABLE weekly_option ADD CONSTRAINT weekly_option_choice_check CHECK (choice BETWEEN 1 AND 4);
ALTER TABLE weekly_answer DROP COLUMN response;
ALTER TABLE weekly_question DROP COLUMN format;

DROP TRIGGER interaction ON message;
DROP TRIGGER interaction ON profile_relationship;
DROP TRIGGER interaction ON profile_like;
DROP TRIGGER interaction ON comment;
DROP TRIGGER interaction ON post;
DROP TRIGGER interaction ON message_like;
DROP TRIGGER interaction ON comment_like;
DROP FUNCTION check_interaction();

DROP TRIGGER saved_member ON chat_profile;
DROP FUNCTION guard_saved_member();
ALTER TABLE chat DROP CONSTRAINT saved_member_fk;
ALTER TABLE chat DROP COLUMN saved_owner_id;
ALTER TABLE message DROP COLUMN saved_post_id;

-- Права могли существовать до миграции, поэтому они сохраняются.
COMMIT;
