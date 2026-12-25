-- Запускать администратором в целевой базе после всех миграций (psql -v ON_ERROR_STOP=1).
-- \password kvmm_app - установка пароля.
BEGIN;
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'kvmm_app') THEN
        RAISE EXCEPTION 'Role kvmm_app already exists; audit it before granting privileges';
    END IF;
END $$;
CREATE ROLE kvmm_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
GRANT SELECT, INSERT ON interest, profile_settings, profile_privacy, notification_settings, matching_settings, profile_block, weekly_match, weekly_match_member, weekly_report, weekly_match_activity, weekly_task, weekly_match_xp, weekly_question, weekly_option, weekly_answer TO kvmm_app;
GRANT UPDATE ON profile_settings,profile_privacy,notification_settings,matching_settings,weekly_match,weekly_match_member TO kvmm_app;
GRANT SELECT, INSERT, DELETE ON presentation, presentation_decision, presentation_block TO kvmm_app;
GRANT SELECT ON presentation_queue TO kvmm_app;
GRANT DELETE ON profile_block TO kvmm_app;
ALTER ROLE kvmm_app SET statement_timeout = '5s';
ALTER ROLE kvmm_app SET lock_timeout = '1s';
DO $$ BEGIN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO kvmm_app', current_database());
END $$;
GRANT USAGE ON SCHEMA public TO kvmm_app;

-- Доступ к справочнику и таблицам, используемым запросами приложения
GRANT SELECT ON profile, profile_avatar, profile_interest, profile_relationship,
    profile_like, community, community_avatar, community_member, community_topic,
    post, comment, sticker_pack, sticker, profile_sticker_pack, message_sticker, media, attachment, post_media, comment_media, message_media, chat, chat_profile, message, onlineconf_admin, onlineconf_entry,
    onlineconf_flag_target TO kvmm_app;
GRANT INSERT ON profile, profile_avatar, profile_interest, profile_relationship,
    profile_like, community, community_avatar, community_member, community_topic,
    post, comment, sticker_pack, sticker, profile_sticker_pack, message_sticker, media, attachment, post_media, comment_media, message_media, chat, chat_profile, message, onlineconf_admin, onlineconf_entry,
    onlineconf_flag_target TO kvmm_app;
GRANT UPDATE (claimed) ON attachment TO kvmm_app;
GRANT UPDATE ON sticker_pack, sticker TO kvmm_app;
GRANT DELETE ON profile_sticker_pack TO kvmm_app;
GRANT UPDATE ON profile, profile_avatar, profile_interest, profile_relationship,
    profile_like, community, community_member, community_topic, post, media, chat_profile,
    onlineconf_entry TO kvmm_app;
-- SELECT ... FOR UPDATE при ответе и пересылке требует UPDATE на столбец message.

GRANT UPDATE (message_text,updated_at,deleted_at) ON message TO kvmm_app;
GRANT DELETE ON onlineconf_admin, onlineconf_flag_target TO kvmm_app;

-- Identity-последовательности используются при вставках в перечисленные таблицы
DO $$
DECLARE item record;
BEGIN
    FOR item IN
        SELECT DISTINCT pg_get_serial_sequence(format('%I.%I', table_schema, table_name), column_name) AS seq
        FROM information_schema.columns
        WHERE table_schema = 'public' AND is_identity = 'YES'
          AND table_name IN ('profile', 'profile_avatar', 'profile_interest', 'profile_relationship',
              'profile_like', 'community', 'community_avatar', 'community_member', 'community_topic',
              'post', 'comment', 'sticker_pack', 'sticker', 'media', 'chat', 'chat_profile', 'message', 'onlineconf_admin',
              'onlineconf_entry', 'onlineconf_flag_target')
    LOOP
        IF item.seq IS NOT NULL THEN
            EXECUTE format('GRANT USAGE ON SEQUENCE %s TO kvmm_app', item.seq);
        END IF;
    END LOOP;
END $$;
COMMIT;
