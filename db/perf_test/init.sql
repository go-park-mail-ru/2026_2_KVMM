--
-- PostgreSQL database dump
--

\restrict Sx0rcMO2hdIqxwTVQnIyiXn9wyJrA2k1REl0M0kPVttOOiJTCtGpLZKWkCCBcef

-- Dumped from database version 16.15
-- Dumped by pg_dump version 16.15

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', '', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: -
--

-- *not* creating schema, since initdb creates it


--
-- Name: SCHEMA public; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON SCHEMA public IS '';


--
-- Name: pg_stat_statements; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pg_stat_statements WITH SCHEMA public;


--
-- Name: EXTENSION pg_stat_statements; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION pg_stat_statements IS 'track planning and execution statistics of all SQL statements executed';


--
-- Name: pgcrypto; Type: EXTENSION; Schema: -; Owner: -
--

CREATE EXTENSION IF NOT EXISTS pgcrypto WITH SCHEMA public;


--
-- Name: EXTENSION pgcrypto; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON EXTENSION pgcrypto IS 'cryptographic functions';


--
-- Name: gender_enum; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.gender_enum AS ENUM (
    'male',
    'female',
    'other'
);


--
-- Name: relationships_status_enum; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.relationships_status_enum AS ENUM (
    'request',
    'accepted',
    'canceled'
);


--
-- Name: role_enum; Type: TYPE; Schema: public; Owner: -
--

CREATE TYPE public.role_enum AS ENUM (
    'admin',
    'moderator',
    'owner',
    'member'
);


--
-- Name: are_friends(bigint, bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.are_friends(a bigint, b bigint) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT EXISTS(SELECT FROM profile_relationship WHERE (profile_id_master,profile_id_slave) IN ((a,b),(b,a))
 AND relationships_type='friendship' AND relationships_status='accepted' AND deleted_at IS NULL)
$$;


--
-- Name: check_interaction(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.check_interaction() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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


--
-- Name: guard_relationship(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.guard_relationship() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF NEW.deleted_at IS NULL AND NEW.relationships_status<>'canceled' AND (
   is_blocked(NEW.profile_id_master,NEW.profile_id_slave) OR
   (NEW.relationships_status='request' AND EXISTS (SELECT FROM profile_privacy WHERE profile_id=NEW.profile_id_slave
     AND (requests='nobody' OR (requests='friends' AND NOT are_friends(NEW.profile_id_master,NEW.profile_id_slave)))))) THEN
   RAISE EXCEPTION 'private_requests' USING ERRCODE='P4003';
 END IF;
 RETURN NEW;
END $$;


--
-- Name: guard_saved_member(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.guard_saved_member() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 IF EXISTS(SELECT FROM chat WHERE id=NEW.chat_id AND saved_owner_id IS NOT NULL
           AND (saved_owner_id<>NEW.profile_id OR NEW.deleted_at IS NOT NULL)) THEN
  RAISE EXCEPTION 'saved_owner_only' USING ERRCODE='P4003';
 END IF;
 RETURN NEW;
END $$;


--
-- Name: is_blocked(bigint, bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.is_blocked(a bigint, b bigint) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT EXISTS(SELECT FROM profile_block WHERE (owner_id,target_id) IN ((a,b),(b,a)))
$$;


--
-- Name: permit_message(bigint, bigint, bigint); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.permit_message(sender bigint, recipient bigint, room bigint) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT NOT is_blocked(sender,recipient) AND (
  COALESCE((SELECT messages FROM profile_privacy WHERE profile_id=recipient),'all')='all'
  OR (are_friends(sender,recipient) AND (SELECT messages FROM profile_privacy WHERE profile_id=recipient)='friends')
  OR EXISTS(SELECT FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id
    JOIN weekly_match_member b ON b.match_id=w.id
    WHERE w.chat_id=room AND w.status='active' AND now()>=w.started_at AND now()<w.ends_at
    AND a.profile_id=sender AND b.profile_id=recipient))
$$;


--
-- Name: register_interest(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.register_interest() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
 INSERT INTO interest(name) VALUES(NEW.interest_name) ON CONFLICT DO NOTHING;
 RETURN NEW;
END $$;


--
-- Name: weekly_message(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.weekly_message() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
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


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: attachment; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.attachment (
    media_id bigint NOT NULL,
    owner_profile_id bigint NOT NULL,
    file_name text NOT NULL,
    file_size bigint NOT NULL,
    storage_name text NOT NULL,
    claimed boolean DEFAULT false NOT NULL,
    CONSTRAINT attachment_file_size_check CHECK (((file_size > 0) AND (file_size <= 10485760)))
);


--
-- Name: chat; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.chat (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    saved_owner_id bigint
);


--
-- Name: chat_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.chat ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.chat_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: chat_profile; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.chat_profile (
    profile_id bigint NOT NULL,
    chat_id bigint NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: comment; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.comment (
    id bigint NOT NULL,
    post_id bigint NOT NULL,
    comment_text text,
    author_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone,
    updated_at timestamp with time zone,
    repost_from bigint,
    reply_from bigint,
    CONSTRAINT comment_comment_text_check CHECK ((length(comment_text) <= 256))
);


--
-- Name: comment_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.comment ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.comment_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: comment_like; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.comment_like (
    id bigint NOT NULL,
    comment_id bigint NOT NULL,
    like_by bigint NOT NULL,
    emoji_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: comment_like_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.comment_like ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.comment_like_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: comment_media; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.comment_media (
    comment_id bigint NOT NULL,
    media_id bigint NOT NULL
);


--
-- Name: comment_sticker; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.comment_sticker (
    comment_id bigint NOT NULL,
    sticker_id bigint NOT NULL
);


--
-- Name: community; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.community (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    community_name text NOT NULL,
    bio text NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    CONSTRAINT community_bio_check CHECK ((length(bio) <= 256)),
    CONSTRAINT community_community_name_check CHECK ((length(community_name) <= 128))
);


--
-- Name: community_avatar; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.community_avatar (
    community_id bigint NOT NULL,
    media_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: community_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.community ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.community_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: community_member; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.community_member (
    profile_id bigint NOT NULL,
    community_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    role public.role_enum NOT NULL
);


--
-- Name: community_topic; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.community_topic (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    community_id bigint NOT NULL,
    topic_name text NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT community_topic_topic_name_check CHECK (((char_length(topic_name) >= 1) AND (char_length(topic_name) <= 64)))
);


--
-- Name: community_topic_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.community_topic ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.community_topic_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: emoji_reaction; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.emoji_reaction (
    id bigint NOT NULL,
    emoji_path text NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


--
-- Name: emoji_reaction_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.emoji_reaction ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.emoji_reaction_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: interest; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.interest (
    name text NOT NULL,
    listed boolean DEFAULT false NOT NULL,
    CONSTRAINT interest_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 64)))
);


--
-- Name: matching_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.matching_settings (
    profile_id bigint NOT NULL,
    enabled boolean DEFAULT false NOT NULL,
    frequency text DEFAULT 'weekly'::text NOT NULL,
    mode text DEFAULT 'similar'::text NOT NULL,
    goal text DEFAULT 'friend'::text NOT NULL,
    pace text DEFAULT 'daily'::text NOT NULL,
    auto_rematch boolean DEFAULT true NOT NULL,
    games_enabled boolean DEFAULT true NOT NULL,
    paused boolean DEFAULT false NOT NULL,
    skip_next boolean DEFAULT false NOT NULL,
    use_interests boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    next_at timestamp with time zone DEFAULT now() NOT NULL,
    requested_at timestamp with time zone,
    last_active timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT matching_settings_frequency_check CHECK ((frequency = ANY (ARRAY['weekly'::text, 'fortnight'::text, 'monthly'::text, 'manual'::text]))),
    CONSTRAINT matching_settings_goal_check CHECK ((goal = ANY (ARRAY['friend'::text, 'interests'::text, 'talk'::text]))),
    CONSTRAINT matching_settings_mode_check CHECK ((mode = ANY (ARRAY['similar'::text, 'mixed'::text, 'surprise'::text]))),
    CONSTRAINT matching_settings_pace_check CHECK ((pace = ANY (ARRAY['daily'::text, 'slow'::text, 'often'::text])))
);


--
-- Name: media; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.media (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    media_path text NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


--
-- Name: media_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.media ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.media_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: message; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.message (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    chat_id bigint NOT NULL,
    message_text text,
    author_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone,
    updated_at timestamp with time zone,
    repost_from bigint,
    reply_from bigint,
    saved_post_id bigint,
    CONSTRAINT message_message_text_check CHECK ((length(message_text) <= 256))
);


--
-- Name: message_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.message ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.message_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: message_like; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.message_like (
    id bigint NOT NULL,
    message_id bigint NOT NULL,
    like_by bigint NOT NULL,
    emoji_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: message_like_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.message_like ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.message_like_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: message_media; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.message_media (
    message_id bigint NOT NULL,
    media_id bigint NOT NULL
);


--
-- Name: message_sticker; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.message_sticker (
    message_id bigint NOT NULL,
    sticker_id bigint NOT NULL
);


--
-- Name: notification_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.notification_settings (
    profile_id bigint NOT NULL,
    messages boolean DEFAULT true NOT NULL,
    friend_requests boolean DEFAULT true NOT NULL,
    likes boolean DEFAULT true NOT NULL,
    comments boolean DEFAULT true NOT NULL,
    reposts boolean DEFAULT true NOT NULL,
    community boolean DEFAULT true NOT NULL,
    matching boolean DEFAULT true NOT NULL,
    reminders boolean DEFAULT true NOT NULL,
    final boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: onlineconf_admin; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.onlineconf_admin (
    profile_id bigint NOT NULL,
    profile_uid uuid NOT NULL,
    granted_by_profile_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL
);


--
-- Name: onlineconf_entry; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.onlineconf_entry (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    scope text NOT NULL,
    name text NOT NULL,
    kind text NOT NULL,
    value jsonb,
    rollout smallint,
    created_by_profile_id bigint NOT NULL,
    updated_by_profile_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    CONSTRAINT onlineconf_entry_check CHECK ((((kind = 'config'::text) AND (value IS NOT NULL) AND (rollout IS NULL)) OR ((kind = 'flag'::text) AND (value IS NULL) AND ((rollout >= 0) AND (rollout <= 100))))),
    CONSTRAINT onlineconf_entry_kind_check CHECK ((kind = ANY (ARRAY['config'::text, 'flag'::text]))),
    CONSTRAINT onlineconf_entry_name_check CHECK (((length(name) >= 1) AND (length(name) <= 128))),
    CONSTRAINT onlineconf_entry_scope_check CHECK ((scope = ANY (ARRAY['frontend'::text, 'auth'::text, 'user'::text, 'posts'::text, 'community'::text, 'backend'::text])))
);


--
-- Name: onlineconf_entry_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.onlineconf_entry ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.onlineconf_entry_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: onlineconf_flag_target; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.onlineconf_flag_target (
    entry_id bigint NOT NULL,
    profile_id bigint NOT NULL,
    profile_uid uuid NOT NULL,
    mode text NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT onlineconf_flag_target_mode_check CHECK ((mode = ANY (ARRAY['include'::text, 'exclude'::text])))
);


--
-- Name: permission_test; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.permission_test (
    id integer
);


--
-- Name: post; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.post (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    post_text text,
    author_profile_id bigint,
    author_community_id bigint,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    suggested_community_id bigint,
    suggestion_status text,
    repost_from bigint,
    CONSTRAINT post_author_check CHECK ((((author_profile_id IS NOT NULL) AND (author_community_id IS NULL)) OR ((author_profile_id IS NULL) AND (author_community_id IS NOT NULL)))),
    CONSTRAINT post_post_text_check CHECK ((length(post_text) <= 2048)),
    CONSTRAINT post_suggestion_check CHECK ((((suggested_community_id IS NULL) AND (suggestion_status IS NULL)) OR ((suggested_community_id IS NOT NULL) AND (suggestion_status IS NOT NULL) AND (author_profile_id IS NOT NULL)))),
    CONSTRAINT post_suggestion_status_check CHECK (((suggestion_status IS NULL) OR (suggestion_status = ANY (ARRAY['pending'::text, 'approved'::text]))))
);


--
-- Name: post_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.post ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.post_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: post_media; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.post_media (
    post_id bigint NOT NULL,
    media_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: profile; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    nickname text NOT NULL,
    email text,
    phone_number text,
    profile_name text,
    surname text,
    patronymic text,
    gender public.gender_enum,
    birthday date,
    bio text,
    city text,
    education text,
    workplace text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    password_hash text NOT NULL,
    CONSTRAINT profile_bio_check CHECK ((length(bio) <= 256)),
    CONSTRAINT profile_nickname_check CHECK (((length(nickname) >= 4) AND (length(nickname) <= 32))),
    CONSTRAINT profile_password_hash_check CHECK ((length(password_hash) <= 512)),
    CONSTRAINT profile_patronymic_check CHECK (((length(patronymic) >= 2) AND (length(patronymic) <= 32))),
    CONSTRAINT profile_profile_name_check CHECK (((length(profile_name) >= 2) AND (length(profile_name) <= 32))),
    CONSTRAINT profile_surname_check CHECK (((length(surname) >= 2) AND (length(surname) <= 32)))
);


--
-- Name: profile_avatar; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_avatar (
    profile_id bigint NOT NULL,
    media_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: profile_block; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_block (
    owner_id bigint NOT NULL,
    target_id bigint NOT NULL,
    CONSTRAINT profile_block_check CHECK ((owner_id <> target_id))
);


--
-- Name: profile_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.profile ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.profile_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: profile_interest; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_interest (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    profile_id bigint NOT NULL,
    interest_name text NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone,
    CONSTRAINT profile_interest_interest_name_check CHECK (((char_length(interest_name) >= 1) AND (char_length(interest_name) <= 64)))
);


--
-- Name: profile_interest_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.profile_interest ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.profile_interest_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: profile_like; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_like (
    id bigint NOT NULL,
    profile_id bigint NOT NULL,
    post_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamp with time zone
);


--
-- Name: profile_like_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.profile_like ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.profile_like_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: profile_privacy; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_privacy (
    profile_id bigint NOT NULL,
    profile_name text DEFAULT 'all'::text NOT NULL,
    surname text DEFAULT 'all'::text NOT NULL,
    patronymic text DEFAULT 'all'::text NOT NULL,
    gender text DEFAULT 'all'::text NOT NULL,
    age text DEFAULT 'all'::text NOT NULL,
    birthday text DEFAULT 'all'::text NOT NULL,
    bio text DEFAULT 'all'::text NOT NULL,
    city text DEFAULT 'all'::text NOT NULL,
    education text DEFAULT 'all'::text NOT NULL,
    workplace text DEFAULT 'all'::text NOT NULL,
    interests text DEFAULT 'all'::text NOT NULL,
    friends text DEFAULT 'all'::text NOT NULL,
    communities text DEFAULT 'all'::text NOT NULL,
    messages text DEFAULT 'all'::text NOT NULL,
    requests text DEFAULT 'all'::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT profile_privacy_age_check CHECK ((age = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_bio_check CHECK ((bio = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_birthday_check CHECK ((birthday = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_city_check CHECK ((city = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_communities_check CHECK ((communities = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_education_check CHECK ((education = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_friends_check CHECK ((friends = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_gender_check CHECK ((gender = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_interests_check CHECK ((interests = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_messages_check CHECK ((messages = ANY (ARRAY['all'::text, 'friends'::text, 'nobody'::text]))),
    CONSTRAINT profile_privacy_patronymic_check CHECK ((patronymic = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_profile_name_check CHECK ((profile_name = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_requests_check CHECK ((requests = ANY (ARRAY['all'::text, 'friends'::text, 'nobody'::text]))),
    CONSTRAINT profile_privacy_surname_check CHECK ((surname = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text]))),
    CONSTRAINT profile_privacy_workplace_check CHECK ((workplace = ANY (ARRAY['all'::text, 'friends'::text, 'self'::text])))
);


--
-- Name: profile_relationship; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_relationship (
    profile_id_master bigint NOT NULL,
    profile_id_slave bigint NOT NULL,
    relationships_status public.relationships_status_enum NOT NULL,
    relationships_type text NOT NULL,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    CONSTRAINT profile_relationship_check CHECK ((profile_id_master <> profile_id_slave)),
    CONSTRAINT profile_relationship_relationships_type_check CHECK (((length(relationships_type) >= 1) AND (length(relationships_type) <= 32)))
);


--
-- Name: profile_repost; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_repost (
    profile_id bigint NOT NULL,
    post_id bigint NOT NULL,
    repost_comment text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone
);


--
-- Name: profile_settings; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_settings (
    profile_id bigint NOT NULL,
    theme text DEFAULT 'system'::text NOT NULL,
    timezone text DEFAULT 'UTC'::text NOT NULL,
    seasonal_effects boolean DEFAULT true NOT NULL,
    animations_enabled boolean DEFAULT true NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT profile_settings_theme_check CHECK ((theme = ANY (ARRAY['system'::text, 'light'::text, 'dark'::text]))),
    CONSTRAINT profile_settings_timezone_check CHECK (((length(timezone) >= 1) AND (length(timezone) <= 64)))
);


--
-- Name: profile_sticker_pack; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.profile_sticker_pack (
    profile_id bigint NOT NULL,
    sticker_pack_id bigint NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: schema_migrations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.schema_migrations (
    version bigint NOT NULL,
    dirty boolean NOT NULL
);


--
-- Name: sticker; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sticker (
    id bigint NOT NULL,
    sticker_path text NOT NULL,
    sticker_pack bigint NOT NULL,
    description text,
    created_at timestamp with time zone DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamp with time zone,
    deleted_at timestamp with time zone,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    "position" integer DEFAULT 0 NOT NULL
);


--
-- Name: sticker_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.sticker ALTER COLUMN id ADD GENERATED ALWAYS AS IDENTITY (
    SEQUENCE NAME public.sticker_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: sticker_pack; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.sticker_pack (
    id bigint NOT NULL,
    uid uuid DEFAULT gen_random_uuid() NOT NULL,
    name text NOT NULL,
    published boolean DEFAULT true NOT NULL,
    cover_position integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT sticker_pack_cover_position_check CHECK ((cover_position >= 0)),
    CONSTRAINT sticker_pack_name_check CHECK (((char_length(name) >= 1) AND (char_length(name) <= 100)))
);


--
-- Name: sticker_pack_id_seq; Type: SEQUENCE; Schema: public; Owner: -
--

ALTER TABLE public.sticker_pack ALTER COLUMN id ADD GENERATED BY DEFAULT AS IDENTITY (
    SEQUENCE NAME public.sticker_pack_id_seq
    START WITH 1
    INCREMENT BY 1
    NO MINVALUE
    NO MAXVALUE
    CACHE 1
);


--
-- Name: weekly_answer; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_answer (
    match_id uuid NOT NULL,
    profile_id bigint NOT NULL,
    round_no smallint NOT NULL,
    "position" smallint NOT NULL,
    guess boolean NOT NULL,
    choice smallint,
    response text,
    CONSTRAINT weekly_answer_check CHECK (((response IS NULL) OR ((round_no > 0) AND (NOT guess) AND ((length(response) >= 1) AND (length(response) <= 500)))))
);


--
-- Name: weekly_match; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_match (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    chat_id bigint,
    status text DEFAULT 'pending'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    started_at timestamp with time zone,
    ends_at timestamp with time zone,
    final_until timestamp with time zone,
    closed_at timestamp with time zone,
    CONSTRAINT weekly_match_check CHECK ((expires_at > created_at)),
    CONSTRAINT weekly_match_check1 CHECK (((ends_at > started_at) AND (final_until > ends_at))),
    CONSTRAINT weekly_match_status_check CHECK ((status = ANY (ARRAY['pending'::text, 'active'::text, 'final'::text, 'declined'::text, 'expired'::text, 'completed'::text, 'cancelled'::text])))
);


--
-- Name: weekly_match_activity; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_match_activity (
    match_id uuid NOT NULL,
    day_number smallint NOT NULL,
    completed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT weekly_match_activity_day_number_check CHECK (((day_number >= 1) AND (day_number <= 7)))
);


--
-- Name: weekly_match_member; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_match_member (
    match_id uuid NOT NULL,
    profile_id bigint NOT NULL,
    accepted boolean DEFAULT false NOT NULL,
    continuation boolean,
    reserved boolean DEFAULT true NOT NULL
);


--
-- Name: weekly_match_xp; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_match_xp (
    match_id uuid NOT NULL,
    event_key text NOT NULL,
    amount integer NOT NULL,
    CONSTRAINT weekly_match_xp_amount_check CHECK ((amount >= 0))
);


--
-- Name: weekly_option; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_option (
    match_id uuid NOT NULL,
    round_no smallint NOT NULL,
    "position" smallint NOT NULL,
    choice smallint NOT NULL,
    label text NOT NULL,
    CONSTRAINT weekly_option_choice_check CHECK (((choice >= 1) AND (choice <= 5)))
);


--
-- Name: weekly_question; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_question (
    match_id uuid NOT NULL,
    round_no smallint NOT NULL,
    "position" smallint NOT NULL,
    prompt text NOT NULL,
    format text DEFAULT 'single'::text NOT NULL,
    CONSTRAINT weekly_question_format_check CHECK ((format = ANY (ARRAY['text'::text, 'single'::text, 'multi'::text, 'scale'::text]))),
    CONSTRAINT weekly_question_position_check CHECK ((("position" >= 1) AND ("position" <= 30))),
    CONSTRAINT weekly_question_round_no_check CHECK (((round_no >= 0) AND (round_no <= 7)))
);


--
-- Name: weekly_report; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_report (
    match_id uuid NOT NULL,
    profile_id bigint NOT NULL,
    reason text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    reviewed_at timestamp with time zone,
    CONSTRAINT weekly_report_reason_check CHECK (((length(reason) >= 1) AND (length(reason) <= 500)))
);


--
-- Name: weekly_task; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.weekly_task (
    match_id uuid NOT NULL,
    profile_id bigint NOT NULL,
    day_number smallint NOT NULL,
    CONSTRAINT weekly_task_day_number_check CHECK (((day_number >= 1) AND (day_number <= 7)))
);


--
-- Name: attachment attachment_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachment
    ADD CONSTRAINT attachment_pkey PRIMARY KEY (media_id);


--
-- Name: attachment attachment_storage_name_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachment
    ADD CONSTRAINT attachment_storage_name_key UNIQUE (storage_name);


--
-- Name: chat chat_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT chat_pkey PRIMARY KEY (id);


--
-- Name: chat_profile chat_profile_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat_profile
    ADD CONSTRAINT chat_profile_pkey PRIMARY KEY (profile_id, chat_id);


--
-- Name: chat chat_saved_owner_id_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT chat_saved_owner_id_key UNIQUE (saved_owner_id);


--
-- Name: comment_like comment_like_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_like
    ADD CONSTRAINT comment_like_pkey PRIMARY KEY (id);


--
-- Name: comment_media comment_media_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_media
    ADD CONSTRAINT comment_media_pkey PRIMARY KEY (comment_id, media_id);


--
-- Name: comment comment_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment
    ADD CONSTRAINT comment_pkey PRIMARY KEY (id);


--
-- Name: comment_sticker comment_sticker_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_sticker
    ADD CONSTRAINT comment_sticker_pkey PRIMARY KEY (comment_id, sticker_id);


--
-- Name: community_avatar community_avatar_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_avatar
    ADD CONSTRAINT community_avatar_pkey PRIMARY KEY (community_id, media_id);


--
-- Name: community_member community_member_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_member
    ADD CONSTRAINT community_member_pkey PRIMARY KEY (profile_id, community_id);


--
-- Name: community community_name_unique; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community
    ADD CONSTRAINT community_name_unique UNIQUE (community_name);


--
-- Name: community community_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community
    ADD CONSTRAINT community_pkey PRIMARY KEY (id);


--
-- Name: community_topic community_topic_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_topic
    ADD CONSTRAINT community_topic_pkey PRIMARY KEY (id);


--
-- Name: emoji_reaction emoji_reaction_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.emoji_reaction
    ADD CONSTRAINT emoji_reaction_pkey PRIMARY KEY (id);


--
-- Name: interest interest_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.interest
    ADD CONSTRAINT interest_pkey PRIMARY KEY (name);


--
-- Name: matching_settings matching_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.matching_settings
    ADD CONSTRAINT matching_settings_pkey PRIMARY KEY (profile_id);


--
-- Name: media media_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.media
    ADD CONSTRAINT media_pkey PRIMARY KEY (id);


--
-- Name: message_like message_like_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_like
    ADD CONSTRAINT message_like_pkey PRIMARY KEY (id);


--
-- Name: message_media message_media_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_media
    ADD CONSTRAINT message_media_pkey PRIMARY KEY (message_id, media_id);


--
-- Name: message message_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_pkey PRIMARY KEY (id);


--
-- Name: message_sticker message_sticker_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_sticker
    ADD CONSTRAINT message_sticker_pkey PRIMARY KEY (message_id, sticker_id);


--
-- Name: notification_settings notification_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_settings
    ADD CONSTRAINT notification_settings_pkey PRIMARY KEY (profile_id);


--
-- Name: onlineconf_admin onlineconf_admin_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_admin
    ADD CONSTRAINT onlineconf_admin_pkey PRIMARY KEY (profile_id);


--
-- Name: onlineconf_admin onlineconf_admin_profile_uid_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_admin
    ADD CONSTRAINT onlineconf_admin_profile_uid_key UNIQUE (profile_uid);


--
-- Name: onlineconf_entry onlineconf_entry_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_entry
    ADD CONSTRAINT onlineconf_entry_pkey PRIMARY KEY (id);


--
-- Name: onlineconf_entry onlineconf_entry_uid_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_entry
    ADD CONSTRAINT onlineconf_entry_uid_key UNIQUE (uid);


--
-- Name: onlineconf_flag_target onlineconf_flag_target_entry_id_profile_uid_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_flag_target
    ADD CONSTRAINT onlineconf_flag_target_entry_id_profile_uid_key UNIQUE (entry_id, profile_uid);


--
-- Name: onlineconf_flag_target onlineconf_flag_target_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_flag_target
    ADD CONSTRAINT onlineconf_flag_target_pkey PRIMARY KEY (entry_id, profile_id);


--
-- Name: post_media post_media_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post_media
    ADD CONSTRAINT post_media_pkey PRIMARY KEY (post_id, media_id);


--
-- Name: post post_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post
    ADD CONSTRAINT post_pkey PRIMARY KEY (id);


--
-- Name: profile_avatar profile_avatar_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_avatar
    ADD CONSTRAINT profile_avatar_pkey PRIMARY KEY (profile_id, media_id);


--
-- Name: profile_block profile_block_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_block
    ADD CONSTRAINT profile_block_pkey PRIMARY KEY (owner_id, target_id);


--
-- Name: profile_interest profile_interest_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_interest
    ADD CONSTRAINT profile_interest_pkey PRIMARY KEY (id);


--
-- Name: profile_like profile_like_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_like
    ADD CONSTRAINT profile_like_pkey PRIMARY KEY (id);


--
-- Name: profile profile_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile
    ADD CONSTRAINT profile_pkey PRIMARY KEY (id);


--
-- Name: profile_privacy profile_privacy_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_privacy
    ADD CONSTRAINT profile_privacy_pkey PRIMARY KEY (profile_id);


--
-- Name: profile_relationship profile_relationship_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_relationship
    ADD CONSTRAINT profile_relationship_pkey PRIMARY KEY (profile_id_master, profile_id_slave);


--
-- Name: profile_repost profile_repost_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_repost
    ADD CONSTRAINT profile_repost_pkey PRIMARY KEY (profile_id, post_id);


--
-- Name: profile_settings profile_settings_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_settings
    ADD CONSTRAINT profile_settings_pkey PRIMARY KEY (profile_id);


--
-- Name: profile_sticker_pack profile_sticker_pack_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_sticker_pack
    ADD CONSTRAINT profile_sticker_pack_pkey PRIMARY KEY (profile_id, sticker_pack_id);


--
-- Name: schema_migrations schema_migrations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.schema_migrations
    ADD CONSTRAINT schema_migrations_pkey PRIMARY KEY (version);


--
-- Name: sticker_pack sticker_pack_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sticker_pack
    ADD CONSTRAINT sticker_pack_pkey PRIMARY KEY (id);


--
-- Name: sticker_pack sticker_pack_uid_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sticker_pack
    ADD CONSTRAINT sticker_pack_uid_key UNIQUE (uid);


--
-- Name: sticker sticker_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sticker
    ADD CONSTRAINT sticker_pkey PRIMARY KEY (id);


--
-- Name: weekly_answer weekly_answer_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_answer
    ADD CONSTRAINT weekly_answer_pkey PRIMARY KEY (match_id, profile_id, round_no, "position", guess);


--
-- Name: weekly_match_activity weekly_match_activity_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_activity
    ADD CONSTRAINT weekly_match_activity_pkey PRIMARY KEY (match_id, day_number);


--
-- Name: weekly_match_member weekly_match_member_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_member
    ADD CONSTRAINT weekly_match_member_pkey PRIMARY KEY (match_id, profile_id);


--
-- Name: weekly_match weekly_match_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match
    ADD CONSTRAINT weekly_match_pkey PRIMARY KEY (id);


--
-- Name: weekly_match_xp weekly_match_xp_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_xp
    ADD CONSTRAINT weekly_match_xp_pkey PRIMARY KEY (match_id, event_key);


--
-- Name: weekly_option weekly_option_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_option
    ADD CONSTRAINT weekly_option_pkey PRIMARY KEY (match_id, round_no, "position", choice);


--
-- Name: weekly_question weekly_question_match_id_prompt_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_question
    ADD CONSTRAINT weekly_question_match_id_prompt_key UNIQUE (match_id, prompt);


--
-- Name: weekly_question weekly_question_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_question
    ADD CONSTRAINT weekly_question_pkey PRIMARY KEY (match_id, round_no, "position");


--
-- Name: weekly_report weekly_report_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_report
    ADD CONSTRAINT weekly_report_pkey PRIMARY KEY (match_id, profile_id);


--
-- Name: weekly_task weekly_task_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_task
    ADD CONSTRAINT weekly_task_pkey PRIMARY KEY (match_id, profile_id, day_number);


--
-- Name: attachment_owner_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX attachment_owner_idx ON public.attachment USING btree (owner_profile_id);


--
-- Name: chat_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX chat_uid_unique ON public.chat USING btree (uid);


--
-- Name: comment_like_active_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX comment_like_active_unique ON public.comment_like USING btree (comment_id, like_by) WHERE (deleted_at IS NULL);


--
-- Name: comment_post_active_idx; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX comment_post_active_idx ON public.comment USING btree (post_id, id DESC) WHERE (deleted_at IS NULL);


--
-- Name: community_topic_name_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX community_topic_name_unique ON public.community_topic USING btree (community_id, lower(topic_name)) WHERE (deleted_at IS NULL);


--
-- Name: community_topic_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX community_topic_uid_unique ON public.community_topic USING btree (uid);


--
-- Name: community_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX community_uid_unique ON public.community USING btree (uid);


--
-- Name: interest_matching; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX interest_matching ON public.profile_interest USING btree (lower(interest_name), profile_id) WHERE (deleted_at IS NULL);


--
-- Name: match_queue; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX match_queue ON public.matching_settings USING btree (next_at, profile_id) WHERE (enabled AND (NOT paused));


--
-- Name: media_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX media_uid_unique ON public.media USING btree (uid);


--
-- Name: message_like_active_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX message_like_active_unique ON public.message_like USING btree (message_id, like_by) WHERE (deleted_at IS NULL);


--
-- Name: message_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX message_uid_unique ON public.message USING btree (uid);


--
-- Name: one_weekly_slot; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX one_weekly_slot ON public.weekly_match_member USING btree (profile_id) WHERE reserved;


--
-- Name: onlineconf_entry_scope_name_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX onlineconf_entry_scope_name_unique ON public.onlineconf_entry USING btree (scope, lower(name));


--
-- Name: post_active_profile_repost_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX post_active_profile_repost_unique ON public.post USING btree (author_profile_id, repost_from) WHERE ((deleted_at IS NULL) AND (author_profile_id IS NOT NULL) AND (repost_from IS NOT NULL));


--
-- Name: post_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX post_uid_unique ON public.post USING btree (uid);


--
-- Name: profile_email_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_email_unique ON public.profile USING btree (lower(email));


--
-- Name: profile_interest_name_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_interest_name_unique ON public.profile_interest USING btree (profile_id, lower(interest_name)) WHERE (deleted_at IS NULL);


--
-- Name: profile_interest_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_interest_uid_unique ON public.profile_interest USING btree (uid);


--
-- Name: profile_like_active_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_like_active_unique ON public.profile_like USING btree (profile_id, post_id) WHERE (deleted_at IS NULL);


--
-- Name: profile_nickname_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_nickname_unique ON public.profile USING btree (lower(nickname));


--
-- Name: profile_phone_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_phone_unique ON public.profile USING btree (lower(phone_number));


--
-- Name: profile_relationship_active_pair_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_relationship_active_pair_unique ON public.profile_relationship USING btree (LEAST(profile_id_master, profile_id_slave), GREATEST(profile_id_master, profile_id_slave)) WHERE ((deleted_at IS NULL) AND (relationships_status <> 'canceled'::public.relationships_status_enum));


--
-- Name: profile_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX profile_uid_unique ON public.profile USING btree (uid);


--
-- Name: sticker_uid_unique; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX sticker_uid_unique ON public.sticker USING btree (uid);


--
-- Name: weekly_chat; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX weekly_chat ON public.weekly_match USING btree (chat_id) WHERE (status = 'active'::text);


--
-- Name: weekly_history; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX weekly_history ON public.weekly_match_member USING btree (profile_id, match_id);


--
-- Name: weekly_open; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX weekly_open ON public.weekly_match USING btree (status, expires_at, ends_at, final_until) WHERE (closed_at IS NULL);


--
-- Name: comment interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT ON public.comment FOR EACH ROW EXECUTE FUNCTION public.check_interaction();


--
-- Name: comment_like interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON public.comment_like FOR EACH ROW WHEN ((new.deleted_at IS NULL)) EXECUTE FUNCTION public.check_interaction();


--
-- Name: message interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT OR UPDATE OF message_text ON public.message FOR EACH ROW WHEN ((new.deleted_at IS NULL)) EXECUTE FUNCTION public.check_interaction();


--
-- Name: message_like interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON public.message_like FOR EACH ROW WHEN ((new.deleted_at IS NULL)) EXECUTE FUNCTION public.check_interaction();


--
-- Name: post interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT ON public.post FOR EACH ROW WHEN ((new.repost_from IS NOT NULL)) EXECUTE FUNCTION public.check_interaction();


--
-- Name: profile_like interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON public.profile_like FOR EACH ROW WHEN ((new.deleted_at IS NULL)) EXECUTE FUNCTION public.check_interaction();


--
-- Name: profile_relationship interaction; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interaction BEFORE INSERT OR UPDATE ON public.profile_relationship FOR EACH ROW EXECUTE FUNCTION public.check_interaction();


--
-- Name: profile_interest interest_catalog; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER interest_catalog BEFORE INSERT ON public.profile_interest FOR EACH ROW EXECUTE FUNCTION public.register_interest();


--
-- Name: profile_relationship relationship_check; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER relationship_check BEFORE INSERT OR UPDATE ON public.profile_relationship FOR EACH ROW EXECUTE FUNCTION public.guard_relationship();


--
-- Name: chat_profile saved_member; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER saved_member BEFORE INSERT OR UPDATE ON public.chat_profile FOR EACH ROW EXECUTE FUNCTION public.guard_saved_member();


--
-- Name: message weekly_message_check; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER weekly_message_check AFTER INSERT ON public.message FOR EACH ROW EXECUTE FUNCTION public.weekly_message();


--
-- Name: attachment attachment_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachment
    ADD CONSTRAINT attachment_media_id_fkey FOREIGN KEY (media_id) REFERENCES public.media(id);


--
-- Name: attachment attachment_owner_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.attachment
    ADD CONSTRAINT attachment_owner_profile_id_fkey FOREIGN KEY (owner_profile_id) REFERENCES public.profile(id);


--
-- Name: chat_profile chat_profile_chat_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat_profile
    ADD CONSTRAINT chat_profile_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES public.chat(id);


--
-- Name: chat_profile chat_profile_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat_profile
    ADD CONSTRAINT chat_profile_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: chat chat_saved_owner_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT chat_saved_owner_id_fkey FOREIGN KEY (saved_owner_id) REFERENCES public.profile(id);


--
-- Name: comment comment_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment
    ADD CONSTRAINT comment_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.profile(id);


--
-- Name: comment_like comment_like_comment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_like
    ADD CONSTRAINT comment_like_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comment(id);


--
-- Name: comment_like comment_like_emoji_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_like
    ADD CONSTRAINT comment_like_emoji_id_fkey FOREIGN KEY (emoji_id) REFERENCES public.emoji_reaction(id);


--
-- Name: comment_like comment_like_like_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_like
    ADD CONSTRAINT comment_like_like_by_fkey FOREIGN KEY (like_by) REFERENCES public.profile(id);


--
-- Name: comment_media comment_media_comment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_media
    ADD CONSTRAINT comment_media_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comment(id);


--
-- Name: comment_media comment_media_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_media
    ADD CONSTRAINT comment_media_media_id_fkey FOREIGN KEY (media_id) REFERENCES public.media(id);


--
-- Name: comment comment_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment
    ADD CONSTRAINT comment_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.post(id);


--
-- Name: comment comment_reply_from_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment
    ADD CONSTRAINT comment_reply_from_fkey FOREIGN KEY (reply_from) REFERENCES public.comment(id);


--
-- Name: comment comment_repost_from_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment
    ADD CONSTRAINT comment_repost_from_fkey FOREIGN KEY (repost_from) REFERENCES public.comment(id);


--
-- Name: comment_sticker comment_sticker_comment_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_sticker
    ADD CONSTRAINT comment_sticker_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES public.comment(id);


--
-- Name: comment_sticker comment_sticker_sticker_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.comment_sticker
    ADD CONSTRAINT comment_sticker_sticker_id_fkey FOREIGN KEY (sticker_id) REFERENCES public.sticker(id);


--
-- Name: community_avatar community_avatar_community_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_avatar
    ADD CONSTRAINT community_avatar_community_id_fkey FOREIGN KEY (community_id) REFERENCES public.community(id);


--
-- Name: community_avatar community_avatar_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_avatar
    ADD CONSTRAINT community_avatar_media_id_fkey FOREIGN KEY (media_id) REFERENCES public.media(id);


--
-- Name: community_member community_member_community_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_member
    ADD CONSTRAINT community_member_community_id_fkey FOREIGN KEY (community_id) REFERENCES public.community(id);


--
-- Name: community_member community_member_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_member
    ADD CONSTRAINT community_member_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: community_topic community_topic_community_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.community_topic
    ADD CONSTRAINT community_topic_community_fk FOREIGN KEY (community_id) REFERENCES public.community(id);


--
-- Name: profile_interest interest_catalog_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_interest
    ADD CONSTRAINT interest_catalog_fk FOREIGN KEY (interest_name) REFERENCES public.interest(name);


--
-- Name: matching_settings matching_settings_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.matching_settings
    ADD CONSTRAINT matching_settings_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: message message_author_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_author_id_fkey FOREIGN KEY (author_id) REFERENCES public.profile(id);


--
-- Name: message message_chat_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES public.chat(id);


--
-- Name: message_like message_like_emoji_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_like
    ADD CONSTRAINT message_like_emoji_id_fkey FOREIGN KEY (emoji_id) REFERENCES public.emoji_reaction(id);


--
-- Name: message_like message_like_like_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_like
    ADD CONSTRAINT message_like_like_by_fkey FOREIGN KEY (like_by) REFERENCES public.profile(id);


--
-- Name: message_like message_like_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_like
    ADD CONSTRAINT message_like_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.message(id);


--
-- Name: message_media message_media_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_media
    ADD CONSTRAINT message_media_media_id_fkey FOREIGN KEY (media_id) REFERENCES public.media(id);


--
-- Name: message_media message_media_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_media
    ADD CONSTRAINT message_media_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.message(id);


--
-- Name: message message_reply_from_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_reply_from_fkey FOREIGN KEY (reply_from) REFERENCES public.message(id);


--
-- Name: message message_repost_from_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_repost_from_fkey FOREIGN KEY (repost_from) REFERENCES public.message(id);


--
-- Name: message message_saved_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message
    ADD CONSTRAINT message_saved_post_id_fkey FOREIGN KEY (saved_post_id) REFERENCES public.post(id);


--
-- Name: message_sticker message_sticker_message_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_sticker
    ADD CONSTRAINT message_sticker_message_id_fkey FOREIGN KEY (message_id) REFERENCES public.message(id);


--
-- Name: message_sticker message_sticker_sticker_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.message_sticker
    ADD CONSTRAINT message_sticker_sticker_id_fkey FOREIGN KEY (sticker_id) REFERENCES public.sticker(id);


--
-- Name: notification_settings notification_settings_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.notification_settings
    ADD CONSTRAINT notification_settings_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: onlineconf_flag_target onlineconf_flag_target_entry_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.onlineconf_flag_target
    ADD CONSTRAINT onlineconf_flag_target_entry_fk FOREIGN KEY (entry_id) REFERENCES public.onlineconf_entry(id) ON DELETE CASCADE;


--
-- Name: post post_author_community_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post
    ADD CONSTRAINT post_author_community_fk FOREIGN KEY (author_community_id) REFERENCES public.community(id);


--
-- Name: post post_author_profile_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post
    ADD CONSTRAINT post_author_profile_fk FOREIGN KEY (author_profile_id) REFERENCES public.profile(id);


--
-- Name: post_media post_media_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post_media
    ADD CONSTRAINT post_media_media_id_fkey FOREIGN KEY (media_id) REFERENCES public.media(id);


--
-- Name: post_media post_media_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post_media
    ADD CONSTRAINT post_media_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.post(id);


--
-- Name: post post_repost_from_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post
    ADD CONSTRAINT post_repost_from_fk FOREIGN KEY (repost_from) REFERENCES public.post(id);


--
-- Name: post post_suggested_community_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.post
    ADD CONSTRAINT post_suggested_community_fk FOREIGN KEY (suggested_community_id) REFERENCES public.community(id);


--
-- Name: profile_avatar profile_avatar_media_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_avatar
    ADD CONSTRAINT profile_avatar_media_id_fkey FOREIGN KEY (media_id) REFERENCES public.media(id);


--
-- Name: profile_avatar profile_avatar_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_avatar
    ADD CONSTRAINT profile_avatar_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_block profile_block_owner_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_block
    ADD CONSTRAINT profile_block_owner_id_fkey FOREIGN KEY (owner_id) REFERENCES public.profile(id);


--
-- Name: profile_block profile_block_target_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_block
    ADD CONSTRAINT profile_block_target_id_fkey FOREIGN KEY (target_id) REFERENCES public.profile(id);


--
-- Name: profile_interest profile_interest_profile_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_interest
    ADD CONSTRAINT profile_interest_profile_fk FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_like profile_like_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_like
    ADD CONSTRAINT profile_like_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.post(id);


--
-- Name: profile_like profile_like_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_like
    ADD CONSTRAINT profile_like_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_privacy profile_privacy_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_privacy
    ADD CONSTRAINT profile_privacy_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_relationship profile_relationship_profile_id_master_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_relationship
    ADD CONSTRAINT profile_relationship_profile_id_master_fkey FOREIGN KEY (profile_id_master) REFERENCES public.profile(id);


--
-- Name: profile_relationship profile_relationship_profile_id_slave_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_relationship
    ADD CONSTRAINT profile_relationship_profile_id_slave_fkey FOREIGN KEY (profile_id_slave) REFERENCES public.profile(id);


--
-- Name: profile_repost profile_repost_post_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_repost
    ADD CONSTRAINT profile_repost_post_id_fkey FOREIGN KEY (post_id) REFERENCES public.post(id);


--
-- Name: profile_repost profile_repost_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_repost
    ADD CONSTRAINT profile_repost_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_settings profile_settings_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_settings
    ADD CONSTRAINT profile_settings_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_sticker_pack profile_sticker_pack_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_sticker_pack
    ADD CONSTRAINT profile_sticker_pack_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: profile_sticker_pack profile_sticker_pack_sticker_pack_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.profile_sticker_pack
    ADD CONSTRAINT profile_sticker_pack_sticker_pack_id_fkey FOREIGN KEY (sticker_pack_id) REFERENCES public.sticker_pack(id);


--
-- Name: chat saved_member_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.chat
    ADD CONSTRAINT saved_member_fk FOREIGN KEY (saved_owner_id, id) REFERENCES public.chat_profile(profile_id, chat_id) DEFERRABLE INITIALLY DEFERRED;


--
-- Name: sticker sticker_pack_fk; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.sticker
    ADD CONSTRAINT sticker_pack_fk FOREIGN KEY (sticker_pack) REFERENCES public.sticker_pack(id);


--
-- Name: weekly_answer weekly_answer_match_id_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_answer
    ADD CONSTRAINT weekly_answer_match_id_profile_id_fkey FOREIGN KEY (match_id, profile_id) REFERENCES public.weekly_match_member(match_id, profile_id);


--
-- Name: weekly_answer weekly_answer_match_id_round_no_position_choice_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_answer
    ADD CONSTRAINT weekly_answer_match_id_round_no_position_choice_fkey FOREIGN KEY (match_id, round_no, "position", choice) REFERENCES public.weekly_option(match_id, round_no, "position", choice);


--
-- Name: weekly_answer weekly_answer_match_id_round_no_position_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_answer
    ADD CONSTRAINT weekly_answer_match_id_round_no_position_fkey FOREIGN KEY (match_id, round_no, "position") REFERENCES public.weekly_question(match_id, round_no, "position");


--
-- Name: weekly_match_activity weekly_match_activity_match_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_activity
    ADD CONSTRAINT weekly_match_activity_match_id_fkey FOREIGN KEY (match_id) REFERENCES public.weekly_match(id);


--
-- Name: weekly_match weekly_match_chat_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match
    ADD CONSTRAINT weekly_match_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES public.chat(id);


--
-- Name: weekly_match_member weekly_match_member_match_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_member
    ADD CONSTRAINT weekly_match_member_match_id_fkey FOREIGN KEY (match_id) REFERENCES public.weekly_match(id);


--
-- Name: weekly_match_member weekly_match_member_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_member
    ADD CONSTRAINT weekly_match_member_profile_id_fkey FOREIGN KEY (profile_id) REFERENCES public.profile(id);


--
-- Name: weekly_match_xp weekly_match_xp_match_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_match_xp
    ADD CONSTRAINT weekly_match_xp_match_id_fkey FOREIGN KEY (match_id) REFERENCES public.weekly_match(id);


--
-- Name: weekly_option weekly_option_match_id_round_no_position_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_option
    ADD CONSTRAINT weekly_option_match_id_round_no_position_fkey FOREIGN KEY (match_id, round_no, "position") REFERENCES public.weekly_question(match_id, round_no, "position");


--
-- Name: weekly_question weekly_question_match_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_question
    ADD CONSTRAINT weekly_question_match_id_fkey FOREIGN KEY (match_id) REFERENCES public.weekly_match(id);


--
-- Name: weekly_report weekly_report_match_id_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_report
    ADD CONSTRAINT weekly_report_match_id_profile_id_fkey FOREIGN KEY (match_id, profile_id) REFERENCES public.weekly_match_member(match_id, profile_id);


--
-- Name: weekly_task weekly_task_match_id_profile_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.weekly_task
    ADD CONSTRAINT weekly_task_match_id_profile_id_fkey FOREIGN KEY (match_id, profile_id) REFERENCES public.weekly_match_member(match_id, profile_id);


--
-- PostgreSQL database dump complete
--

\unrestrict Sx0rcMO2hdIqxwTVQnIyiXn9wyJrA2k1REl0M0kPVttOOiJTCtGpLZKWkCCBcef

