-- Существующие интересы и их публичные UUID сохраняются. Имя остаётся естественным ключом.
CREATE TABLE interest (
 name text PRIMARY KEY CHECK(char_length(name) BETWEEN 1 AND 64),
 listed boolean NOT NULL DEFAULT false
);
INSERT INTO interest(name,listed) VALUES ('Программирование',true),('Технологии',true),('Искусственный интеллект',true),('Компьютерные игры',true),('Музыка',true),('Кино',true),('Сериалы',true),('Аниме',true),('Футбол',true),('Спорт',true),('Космос',true),('Наука',true),('Фотография',true),('Путешествия',true),('Искусство',true),('Книги',true),('Автомобили',true),('Мемы',true),('Кулинария',true),('История',true);
INSERT INTO interest(name) SELECT DISTINCT interest_name FROM profile_interest ON CONFLICT DO NOTHING;
ALTER TABLE profile_interest ADD CONSTRAINT interest_catalog_fk FOREIGN KEY(interest_name) REFERENCES interest(name);
CREATE INDEX interest_matching ON profile_interest(lower(interest_name),profile_id) WHERE deleted_at IS NULL;
CREATE FUNCTION register_interest() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO interest(name) VALUES(NEW.interest_name) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;
CREATE TRIGGER interest_catalog BEFORE INSERT ON profile_interest FOR EACH ROW EXECUTE FUNCTION register_interest();

CREATE TABLE profile_settings (
 profile_id bigint PRIMARY KEY REFERENCES profile(id),
 theme text NOT NULL DEFAULT 'system' CHECK (theme IN ('system','light','dark')),
 timezone text NOT NULL DEFAULT 'UTC' CHECK(length(timezone) BETWEEN 1 AND 64),
 seasonal_effects boolean NOT NULL DEFAULT true,
 animations_enabled boolean NOT NULL DEFAULT true,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE profile_privacy (
 profile_id bigint PRIMARY KEY REFERENCES profile(id),
 profile_name text NOT NULL DEFAULT 'all' CHECK (profile_name IN ('all','friends','self')),
 surname text NOT NULL DEFAULT 'all' CHECK (surname IN ('all','friends','self')),
 patronymic text NOT NULL DEFAULT 'all' CHECK (patronymic IN ('all','friends','self')),
 gender text NOT NULL DEFAULT 'all' CHECK (gender IN ('all','friends','self')),
 age text NOT NULL DEFAULT 'all' CHECK (age IN ('all','friends','self')),
 birthday text NOT NULL DEFAULT 'all' CHECK (birthday IN ('all','friends','self')),
 bio text NOT NULL DEFAULT 'all' CHECK (bio IN ('all','friends','self')),
 city text NOT NULL DEFAULT 'all' CHECK (city IN ('all','friends','self')),
 education text NOT NULL DEFAULT 'all' CHECK (education IN ('all','friends','self')),
 workplace text NOT NULL DEFAULT 'all' CHECK (workplace IN ('all','friends','self')),
 interests text NOT NULL DEFAULT 'all' CHECK (interests IN ('all','friends','self')),
 friends text NOT NULL DEFAULT 'all' CHECK (friends IN ('all','friends','self')),
 communities text NOT NULL DEFAULT 'all' CHECK (communities IN ('all','friends','self')),
 messages text NOT NULL DEFAULT 'all' CHECK (messages IN ('all','friends','nobody')),
 requests text NOT NULL DEFAULT 'all' CHECK (requests IN ('all','friends','nobody')),
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE notification_settings (
 profile_id bigint PRIMARY KEY REFERENCES profile(id),
 messages boolean NOT NULL DEFAULT true,
 friend_requests boolean NOT NULL DEFAULT true,
 likes boolean NOT NULL DEFAULT true,
 comments boolean NOT NULL DEFAULT true,
 reposts boolean NOT NULL DEFAULT true,
 community boolean NOT NULL DEFAULT true,
 matching boolean NOT NULL DEFAULT true,
 reminders boolean NOT NULL DEFAULT true,
 final boolean NOT NULL DEFAULT true,
 updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE matching_settings (
 profile_id bigint PRIMARY KEY REFERENCES profile(id),
 enabled boolean NOT NULL DEFAULT false,
 frequency text NOT NULL DEFAULT 'weekly' CHECK (frequency IN ('weekly','fortnight','monthly','manual')),
 mode text NOT NULL DEFAULT 'similar' CHECK (mode IN ('similar','mixed','surprise')),
 goal text NOT NULL DEFAULT 'friend' CHECK (goal IN ('friend','interests','talk')),
 pace text NOT NULL DEFAULT 'daily' CHECK (pace IN ('daily','slow','often')),
 auto_rematch boolean NOT NULL DEFAULT true,
 games_enabled boolean NOT NULL DEFAULT true,
 paused boolean NOT NULL DEFAULT false,
 skip_next boolean NOT NULL DEFAULT false,
 use_interests boolean NOT NULL DEFAULT true,
 updated_at timestamptz NOT NULL DEFAULT now(),
 next_at timestamptz NOT NULL DEFAULT now(),
 requested_at timestamptz,
 last_active timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX match_queue ON matching_settings(next_at, profile_id) WHERE enabled AND NOT paused;
CREATE TABLE profile_block (
 owner_id bigint REFERENCES profile(id), target_id bigint REFERENCES profile(id),
 PRIMARY KEY(owner_id,target_id), CHECK(owner_id<>target_id)
);
CREATE FUNCTION is_blocked(a bigint,b bigint) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT FROM profile_block WHERE (owner_id,target_id) IN ((a,b),(b,a)))
$$;
CREATE FUNCTION are_friends(a bigint,b bigint) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT FROM profile_relationship WHERE (profile_id_master,profile_id_slave) IN ((a,b),(b,a))
 AND relationships_type='friendship' AND relationships_status='accepted' AND deleted_at IS NULL)
$$;

CREATE TABLE weekly_match (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 chat_id bigint REFERENCES chat(id),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','active','final','declined','expired','completed','cancelled')),
 created_at timestamptz NOT NULL DEFAULT now(), expires_at timestamptz NOT NULL,
 started_at timestamptz, ends_at timestamptz, final_until timestamptz, closed_at timestamptz,
 CHECK (expires_at>created_at), CHECK (ends_at>started_at AND final_until>ends_at)
);
CREATE INDEX weekly_open ON weekly_match(status,expires_at,ends_at,final_until) WHERE closed_at IS NULL;
CREATE INDEX weekly_chat ON weekly_match(chat_id) WHERE status='active';
CREATE TABLE weekly_match_member (
 match_id uuid REFERENCES weekly_match(id), profile_id bigint REFERENCES profile(id),
 accepted boolean NOT NULL DEFAULT false, continuation boolean,
 reserved boolean NOT NULL DEFAULT true, PRIMARY KEY(match_id,profile_id)
);
CREATE UNIQUE INDEX one_weekly_slot ON weekly_match_member(profile_id) WHERE reserved;
CREATE INDEX weekly_history ON weekly_match_member(profile_id,match_id);
CREATE TABLE weekly_report (
 match_id uuid, profile_id bigint, reason text NOT NULL CHECK(length(reason) BETWEEN 1 AND 500),
 created_at timestamptz NOT NULL DEFAULT now(), reviewed_at timestamptz,
 PRIMARY KEY(match_id,profile_id), FOREIGN KEY(match_id,profile_id) REFERENCES weekly_match_member
);
CREATE TABLE weekly_match_activity (
 match_id uuid REFERENCES weekly_match(id), day_number smallint CHECK(day_number BETWEEN 1 AND 7),
 completed_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(match_id,day_number)
);
CREATE TABLE weekly_task (
 match_id uuid, profile_id bigint, day_number smallint CHECK(day_number BETWEEN 1 AND 7),
 PRIMARY KEY(match_id,profile_id,day_number), FOREIGN KEY(match_id,profile_id) REFERENCES weekly_match_member
);
CREATE TABLE weekly_match_xp (
 match_id uuid REFERENCES weekly_match(id), event_key text, amount integer NOT NULL CHECK(amount>=0),
 PRIMARY KEY(match_id,event_key)
);
-- Нулевой раунд — финал. Снимок вопроса не меняется вместе с банком.
CREATE TABLE weekly_question (
 match_id uuid REFERENCES weekly_match(id), round_no smallint CHECK(round_no BETWEEN 0 AND 7),
 position smallint CHECK(position BETWEEN 1 AND 30), prompt text NOT NULL,
 PRIMARY KEY(match_id,round_no,position), UNIQUE(match_id,prompt)
);
CREATE TABLE weekly_option (
 match_id uuid, round_no smallint, position smallint, choice smallint CHECK(choice BETWEEN 1 AND 4),
 label text NOT NULL, PRIMARY KEY(match_id,round_no,position,choice),
 FOREIGN KEY(match_id,round_no,position) REFERENCES weekly_question
);
CREATE TABLE weekly_answer (
 match_id uuid, profile_id bigint, round_no smallint, position smallint, guess boolean, choice smallint,
 PRIMARY KEY(match_id,profile_id,round_no,position,guess),
 FOREIGN KEY(match_id,profile_id) REFERENCES weekly_match_member,
 FOREIGN KEY(match_id,round_no,position) REFERENCES weekly_question,
 FOREIGN KEY(match_id,round_no,position,choice) REFERENCES weekly_option
);
CREATE FUNCTION permit_message(sender bigint, recipient bigint, room bigint) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT NOT is_blocked(sender,recipient) AND (
  COALESCE((SELECT messages FROM profile_privacy WHERE profile_id=recipient),'all')='all'
  OR (are_friends(sender,recipient) AND (SELECT messages FROM profile_privacy WHERE profile_id=recipient)='friends')
  OR EXISTS(SELECT FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id
    JOIN weekly_match_member b ON b.match_id=w.id
    WHERE w.chat_id=room AND w.status='active' AND now()>=w.started_at AND now()<w.ends_at
    AND a.profile_id=sender AND b.profile_id=recipient))
$$;
CREATE FUNCTION weekly_message() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE m weekly_match; d integer;
BEGIN
 SELECT * INTO m FROM weekly_match WHERE chat_id=NEW.chat_id AND status='active' FOR UPDATE;
 IF EXISTS (SELECT FROM chat_profile WHERE chat_id=NEW.chat_id AND deleted_at IS NULL AND profile_id<>NEW.author_id
            AND NOT permit_message(NEW.author_id,profile_id,NEW.chat_id)) THEN
    RAISE EXCEPTION 'private_messages' USING ERRCODE='P4003';
 END IF;
 IF m.id IS NOT NULL AND NEW.created_at>=m.started_at AND NEW.created_at<m.ends_at AND NEW.deleted_at IS NULL
 AND EXISTS(SELECT FROM weekly_match_member WHERE match_id=m.id AND profile_id=NEW.author_id) THEN
   d := floor(extract(epoch FROM NEW.created_at-m.started_at)/86400);
   IF EXISTS(SELECT FROM message msg JOIN weekly_match_member wm ON wm.match_id=m.id AND wm.profile_id=msg.author_id
     WHERE msg.chat_id=m.chat_id AND msg.author_id<>NEW.author_id AND msg.deleted_at IS NULL
     AND msg.created_at>=m.started_at+d*interval '24 hours' AND msg.created_at<m.started_at+(d+1)*interval '24 hours') THEN
     INSERT INTO weekly_match_activity(match_id,day_number) VALUES(m.id,d+1) ON CONFLICT DO NOTHING;
   END IF;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER weekly_message_check AFTER INSERT ON message FOR EACH ROW EXECUTE FUNCTION weekly_message();
CREATE FUNCTION guard_relationship() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.deleted_at IS NULL AND NEW.relationships_status<>'canceled' AND (
   is_blocked(NEW.profile_id_master,NEW.profile_id_slave) OR
   (NEW.relationships_status='request' AND EXISTS (SELECT FROM profile_privacy WHERE profile_id=NEW.profile_id_slave
     AND (requests='nobody' OR (requests='friends' AND NOT are_friends(NEW.profile_id_master,NEW.profile_id_slave)))))) THEN
   RAISE EXCEPTION 'private_requests' USING ERRCODE='P4003';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER relationship_check BEFORE INSERT OR UPDATE ON profile_relationship FOR EACH ROW EXECUTE FUNCTION guard_relationship();

DO $$ BEGIN IF EXISTS(SELECT FROM pg_roles WHERE rolname='kvmm_app') THEN
GRANT SELECT, INSERT ON interest, profile_settings, profile_privacy, notification_settings, matching_settings, profile_block, weekly_match, weekly_match_member, weekly_report, weekly_match_activity, weekly_task, weekly_match_xp, weekly_question, weekly_option, weekly_answer TO kvmm_app;
GRANT UPDATE ON profile_settings,profile_privacy,notification_settings,matching_settings,weekly_match,weekly_match_member TO kvmm_app;
GRANT DELETE ON profile_block TO kvmm_app;
END IF; END $$;
