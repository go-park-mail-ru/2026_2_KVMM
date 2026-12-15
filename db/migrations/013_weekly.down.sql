DROP TRIGGER relationship_check ON profile_relationship;
DROP TRIGGER weekly_message_check ON message;
DROP TRIGGER interest_catalog ON profile_interest;
DROP FUNCTION guard_relationship(), weekly_message(), register_interest(), permit_message(bigint,bigint,bigint), are_friends(bigint,bigint), is_blocked(bigint,bigint);
ALTER TABLE profile_interest DROP CONSTRAINT interest_catalog_fk;
DROP INDEX interest_matching;
DROP TABLE weekly_answer, weekly_option, weekly_question, weekly_match_xp, weekly_task, weekly_match_activity, weekly_report, weekly_match_member, weekly_match, profile_block, matching_settings, notification_settings, profile_privacy, profile_settings, interest;
