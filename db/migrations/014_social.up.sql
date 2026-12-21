ALTER TABLE weekly_question ADD COLUMN format text NOT NULL DEFAULT 'single'
 CHECK(format IN ('text','single','multi','scale'));
ALTER TABLE weekly_option DROP CONSTRAINT weekly_option_choice_check,
 ADD CHECK(choice BETWEEN 1 AND 5);
ALTER TABLE weekly_answer ADD COLUMN response text CHECK(response IS NULL OR round_no>0 AND NOT guess AND length(response) BETWEEN 1 AND 500);

-- Serialize direct actions with the private-chat lock, including WS writes.
CREATE FUNCTION check_interaction() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE a bigint; b bigint;
BEGIN
 CASE TG_TABLE_NAME
 WHEN 'message' THEN
  a:=NEW.author_id;
  IF NOT EXISTS(SELECT FROM chat_profile WHERE chat_id=NEW.chat_id AND profile_id=a AND deleted_at IS NULL) THEN
   RAISE EXCEPTION 'not_member' USING ERRCODE='P4003';
  END IF;
  SELECT profile_id INTO b FROM chat_profile WHERE chat_id=NEW.chat_id AND profile_id<>a LIMIT 1;
 WHEN 'profile_relationship' THEN
  IF NEW.deleted_at IS NOT NULL OR NEW.relationships_status='canceled' THEN RETURN NEW; END IF;
  a:=NEW.profile_id_master; b:=NEW.profile_id_slave;
 WHEN 'profile_like' THEN
  a:=NEW.profile_id; SELECT author_profile_id INTO b FROM post WHERE id=NEW.post_id;
 WHEN 'comment' THEN
  a:=NEW.author_id; SELECT author_profile_id INTO b FROM post WHERE id=NEW.post_id;
 WHEN 'post' THEN
  a:=NEW.author_profile_id; SELECT author_profile_id INTO b FROM post WHERE id=NEW.repost_from;
 WHEN 'message_like' THEN
  a:=NEW.like_by; SELECT author_id INTO b FROM message WHERE id=NEW.message_id;
 WHEN 'comment_like' THEN
  a:=NEW.like_by; SELECT author_id INTO b FROM comment WHERE id=NEW.comment_id;
 END CASE;
 IF a IS NOT NULL AND b IS NOT NULL AND a<>b THEN
  PERFORM pg_advisory_xact_lock(hashtextextended('private-chat:'||least(a,b)||':'||greatest(a,b),0));
  IF is_blocked(a,b) OR (SELECT count(*) FROM profile WHERE id IN(a,b) AND deleted_at IS NULL)<>2 THEN
   RAISE EXCEPTION 'private_interaction' USING ERRCODE='P4003';
  END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER interaction BEFORE INSERT OR UPDATE OF message_text ON message FOR EACH ROW WHEN (NEW.deleted_at IS NULL) EXECUTE FUNCTION check_interaction();
CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON profile_relationship FOR EACH ROW EXECUTE FUNCTION check_interaction();
CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON profile_like FOR EACH ROW WHEN (NEW.deleted_at IS NULL) EXECUTE FUNCTION check_interaction();
CREATE TRIGGER interaction BEFORE INSERT ON comment FOR EACH ROW EXECUTE FUNCTION check_interaction();
CREATE TRIGGER interaction BEFORE INSERT ON post FOR EACH ROW WHEN (NEW.repost_from IS NOT NULL) EXECUTE FUNCTION check_interaction();
CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON message_like FOR EACH ROW WHEN (NEW.deleted_at IS NULL) EXECUTE FUNCTION check_interaction();
CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON comment_like FOR EACH ROW WHEN (NEW.deleted_at IS NULL) EXECUTE FUNCTION check_interaction();
DO $$ BEGIN IF EXISTS(SELECT FROM pg_roles WHERE rolname='kvmm_app') THEN  GRANT UPDATE(updated_at,deleted_at) ON message TO kvmm_app; END IF; END $$;
ALTER TABLE message ADD COLUMN saved_post_id bigint REFERENCES post(id);

-- A NULL owner denotes a direct room. Preserve any historical one-member room.
ALTER TABLE chat ADD COLUMN saved_owner_id bigint UNIQUE REFERENCES profile(id);
UPDATE chat c SET saved_owner_id=s.owner_id FROM (
 SELECT chat_id,min(profile_id) owner_id FROM chat_profile GROUP BY chat_id HAVING count(*)=1
) s WHERE c.id=s.chat_id;
ALTER TABLE chat ADD CONSTRAINT saved_member_fk FOREIGN KEY(saved_owner_id,id)
 REFERENCES chat_profile(profile_id,chat_id) DEFERRABLE INITIALLY DEFERRED;
CREATE FUNCTION guard_saved_member() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF EXISTS(SELECT FROM chat WHERE id=NEW.chat_id AND saved_owner_id IS NOT NULL
           AND (saved_owner_id<>NEW.profile_id OR NEW.deleted_at IS NOT NULL)) THEN
  RAISE EXCEPTION 'saved_owner_only' USING ERRCODE='P4003';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER saved_member BEFORE INSERT OR UPDATE ON chat_profile FOR EACH ROW EXECUTE FUNCTION guard_saved_member();
