package repository

import (
	"context"
	"fmt"
	"strings"

	"kvmm/internal/domain"
)

func (t *socialTransaction) EnsureSettings(ctx context.Context, id int64) error {
	for _, table := range []string{"profile_settings", "profile_privacy", "notification_settings", "matching_settings"} {
		if _, err := t.tx.Exec(ctx, fmt.Sprintf(socialEnsureSettingsQuery, table), id); err != nil {
			return err
		}
	}
	return nil
}
func (t *socialTransaction) ReadSettings(ctx context.Context, id int64) (map[string]any, error) {
	var out map[string]any
	err := t.tx.QueryRow(ctx, socialReadSettingsQuery, id).Scan(&out)
	return out, normalizeSocialError(err)
}
func (t *socialTransaction) UpdateSettings(ctx context.Context, id int64, section string, updates []domain.SocialSettingUpdate, clear bool) error {
	tables := map[string]string{"general": "profile_settings", "privacy": "profile_privacy", "notifications": "notification_settings", "matching": "matching_settings"}
	table, ok := tables[section]
	if !ok {
		return fmt.Errorf("unknown social settings section %q", section)
	}
	sets := []string{"updated_at=now()"}
	args := []any{id}
	for _, update := range updates {
		args = append(args, update.Value)
		sets = append(sets, fmt.Sprintf("%s=$%d", update.Name, len(args)))
	}
	if clear {
		sets = append(sets, "requested_at=NULL")
	}
	_, err := t.tx.Exec(ctx, fmt.Sprintf(socialUpdateSettingsQuery, table, strings.Join(sets, ",")), args...)
	return err
}
func (t *socialTransaction) MarkActive(ctx context.Context, id int64) error {
	_, err := t.tx.Exec(ctx, socialMarkActiveQuery, id)
	return err
}
func (t *socialTransaction) MatchHistory(ctx context.Context, id int64) ([]map[string]any, error) {
	var history []map[string]any
	err := t.tx.QueryRow(ctx, socialMatchHistoryQuery, id).Scan(&history)
	return history, normalizeSocialError(err)
}
func (t *socialTransaction) ReservedMatch(ctx context.Context, id int64) (string, error) {
	var mid string
	err := t.tx.QueryRow(ctx, socialReservedMatchQuery, id).Scan(&mid)
	return mid, normalizeSocialError(err)
}
func (t *socialTransaction) MatchView(ctx context.Context, me, peer int64, id string, day int, interests bool) (domain.SocialMatchView, error) {
	var out domain.SocialMatchView
	err := t.tx.QueryRow(ctx, socialMatchViewQuery, me, peer, id, day, interests).Scan(&out.Peer, &out.Days, &out.XP, &out.Tasks, &out.Mine, &out.Blocked)
	return out, normalizeSocialError(err)
}

const (
	socialEnsureSettingsQuery = "INSERT INTO %s(profile_id) VALUES($1) ON CONFLICT DO NOTHING"
	socialUpdateSettingsQuery = "UPDATE %s SET %s WHERE profile_id=$1"
	socialReadSettingsQuery   = `SELECT jsonb_build_object('general',to_jsonb(g)-'profile_id','privacy',to_jsonb(p)-'profile_id',
 'notifications',to_jsonb(n)-'profile_id','matching',to_jsonb(m)-'profile_id',
 'catalog',ARRAY(SELECT name FROM interest WHERE listed ORDER BY name),
 'blocks',COALESCE((SELECT jsonb_agg(jsonb_build_object('uid',u.uid,'nickname',u.nickname,'avatar_url',(SELECT media_path FROM profile_avatar a JOIN media f ON f.id=a.media_id WHERE a.profile_id=u.id AND a.deleted_at IS NULL AND f.deleted_at IS NULL ORDER BY a.created_at DESC LIMIT 1))) FROM profile_block b JOIN profile u ON b.target_id=u.id WHERE b.owner_id=$1),'[]'))
 FROM profile_settings g JOIN profile_privacy p USING(profile_id) JOIN notification_settings n USING(profile_id)
 JOIN matching_settings m USING(profile_id) WHERE profile_id=$1`
	socialMarkActiveQuery   = "UPDATE matching_settings SET last_active=now() WHERE profile_id=$1 AND enabled AND last_active<now()-interval '1 hour'"
	socialMatchHistoryQuery = `SELECT coalesce(jsonb_agg(row_to_json(h)),'[]') FROM (
 SELECT w.id,p.nickname,w.status,w.created_at FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id
 JOIN weekly_match_member b ON b.match_id=w.id AND a.profile_id<>b.profile_id JOIN profile p ON b.profile_id=p.id
 WHERE a.profile_id=$1 AND w.closed_at IS NOT NULL AND w.started_at IS NOT NULL ORDER BY w.created_at DESC LIMIT 50) h`
	socialReservedMatchQuery = "SELECT coalesce((SELECT match_id::text FROM weekly_match_member WHERE profile_id=$1 AND reserved),'')"
	socialMatchViewQuery     = `SELECT jsonb_build_object('uid',p.uid,'nickname',p.nickname,
 'avatar_url',(SELECT media_path FROM profile_avatar a JOIN media f ON f.id=a.media_id WHERE a.profile_id=p.id AND a.deleted_at IS NULL AND f.deleted_at IS NULL ORDER BY a.created_at DESC LIMIT 1),
 'common',CASE WHEN coalesce(v.interests,'all')='all' AND coalesce(v2.interests,'all')='all' AND NOT is_blocked($1,$2) AND $5
 THEN ARRAY(SELECT a.interest_name FROM profile_interest a JOIN profile_interest b ON lower(a.interest_name)=lower(b.interest_name)
 WHERE a.profile_id=$1 AND b.profile_id=$2 AND a.deleted_at IS NULL AND b.deleted_at IS NULL) ELSE ARRAY[]::text[] END),
 ARRAY(SELECT day_number::int FROM weekly_match_activity WHERE match_id=$3 ORDER BY day_number),
 (SELECT coalesce(sum(amount),0) FROM weekly_match_xp WHERE match_id=$3),
 (SELECT count(*) FROM weekly_match_xp WHERE match_id=$3 AND event_key LIKE 'task:%'),
 EXISTS(SELECT FROM weekly_task WHERE match_id=$3 AND day_number=$4 AND profile_id=$1),
 EXISTS(SELECT FROM profile_block WHERE owner_id=$1 AND target_id=$2)
 FROM profile p LEFT JOIN profile_privacy v ON v.profile_id=p.id LEFT JOIN profile_privacy v2 ON v2.profile_id=$1 WHERE p.id=$2`
)
