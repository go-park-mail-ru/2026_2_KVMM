package social

import (
	"context"
	"github.com/jackc/pgx/v5"
)

func streak(days []int, today int) (int, int) {
	run, best, last := 0, 0, 0
	for _, d := range days {
		if d != last+1 {
			run = 0
		}
		run++
		best = max(run, best)
		last = d
	}
	if last < today-1 {
		run = 0
	}
	return run, best
}
func (s *Service) weekly(ctx context.Context, id int64, o *options, mid string) (object, error) {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "UPDATE matching_settings SET last_active=now() WHERE profile_id=$1 AND enabled AND last_active<now()-interval '1 hour'", id); e != nil {
		return nil, e
	}
	var history []object
	e = tx.QueryRow(ctx, `SELECT coalesce(jsonb_agg(row_to_json(h)),'[]') FROM (
 SELECT w.id,p.nickname,w.status,w.created_at FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id
 JOIN weekly_match_member b ON b.match_id=w.id AND a.profile_id<>b.profile_id JOIN profile p ON b.profile_id=p.id
 WHERE a.profile_id=$1 AND w.closed_at IS NOT NULL AND w.started_at IS NOT NULL ORDER BY w.created_at DESC LIMIT 50) h`, id).Scan(&history)
	if e != nil {
		return nil, e
	}
	out := object{"history": history}
	if mid == "" {
		if e = tx.QueryRow(ctx, "SELECT coalesce((SELECT match_id::text FROM weekly_match_member WHERE profile_id=$1 AND reserved),'')", id).Scan(&mid); e != nil {
			return nil, e
		}
	}
	if mid != "" {
		m, err := readMatch(ctx, tx, mid, id, false)
		if err != nil {
			return nil, err
		}
		if m.Status == "pending" && !m.safe(ctx, tx) {
			return out, tx.Commit(ctx)
		}
		if m.Status != "pending" || o.pair(m.Me, m.Peer, "weekly_match_enabled") {
			card, err := m.view(ctx, tx, o)
			if err != nil {
				return nil, err
			}
			out["match"] = card
		}
	}
	return out, tx.Commit(ctx)
}
func (m match) view(ctx context.Context, tx pgx.Tx, o *options) (object, error) {
	var peer object
	var days []int
	var xp, tasks int
	var mine, reported, blocked bool
	e := tx.QueryRow(ctx, `SELECT jsonb_build_object('uid',p.uid,'nickname',p.nickname,
 'avatar_url',(SELECT media_path FROM profile_avatar a JOIN media f ON f.id=a.media_id WHERE a.profile_id=p.id AND a.deleted_at IS NULL AND f.deleted_at IS NULL ORDER BY a.created_at DESC LIMIT 1),
 'common',CASE WHEN coalesce(v.interests,'all')='all' AND coalesce(v2.interests,'all')='all' AND NOT is_blocked($1,$2) AND $5
 THEN ARRAY(SELECT a.interest_name FROM profile_interest a JOIN profile_interest b ON lower(a.interest_name)=lower(b.interest_name)
 WHERE a.profile_id=$1 AND b.profile_id=$2 AND a.deleted_at IS NULL AND b.deleted_at IS NULL) ELSE ARRAY[]::text[] END),
 ARRAY(SELECT day_number::int FROM weekly_match_activity WHERE match_id=$3 ORDER BY day_number),
 (SELECT coalesce(sum(amount),0) FROM weekly_match_xp WHERE match_id=$3),
 (SELECT count(*) FROM weekly_match_xp WHERE match_id=$3 AND event_key LIKE 'task:%'),
 EXISTS(SELECT FROM weekly_task WHERE match_id=$3 AND day_number=$4 AND profile_id=$1),
 EXISTS(SELECT FROM weekly_report WHERE match_id=$3 AND profile_id=$1),
 EXISTS(SELECT FROM profile_block WHERE owner_id=$1 AND target_id=$2)
 FROM profile p LEFT JOIN profile_privacy v ON v.profile_id=p.id LEFT JOIN profile_privacy v2 ON v2.profile_id=$1 WHERE p.id=$2`,
		m.Me, m.Peer, m.ID, m.Day, o.pair(m.Me, m.Peer, "profile_interests_enabled")).Scan(&peer, &days, &xp, &tasks, &mine, &reported, &blocked)
	if e != nil {
		return nil, e
	}
	run, best := streak(days, min(m.Day, m.Days+1))
	out := object{"id": m.ID, "status": m.Status, "peer": peer, "chat": m.Chat, "accepted": m.Accepted, "friends": m.Friends,
		"expires": m.Expires, "ends": m.End, "final_until": m.Final, "day": min(m.Day, m.Days), "duration": m.Days,
		"days": days, "streak": run, "best": best, "xp": xp, "tasks": tasks, "task_done": mine, "reported": reported, "blocked": blocked, "voted": m.Continue != nil}
	round := 0
	if m.Status == "active" {
		round = m.Day
	}
	open := m.available(o, round)
	if open && round > 0 {
		out["task"] = daily[round-1]
	}
	if open || m.Status == "completed" || m.Status == "final" {
		g, e := m.game(ctx, tx, round)
		if e != nil {
			return nil, e
		}
		if open || g.Stage == "results" {
			out["game"] = g
		}
	}
	return out, nil
}
