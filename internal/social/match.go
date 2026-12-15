package social

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
)

type match struct {
	ID, Status                   string
	Me, Peer                     int64
	Accepted, BothGames, Friends bool
	Continue                     *bool
	Expires                      time.Time
	Start, End, Final            *time.Time
	Chat                         string
	Day, Days                    int
}

func readMatch(ctx context.Context, tx pgx.Tx, mid string, user int64, lock bool) (match, error) {
	m := match{ID: mid}
	if !helpers.IsUUID(mid) {
		return m, invalid
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF w"
	}
	err := tx.QueryRow(ctx, `SELECT w.status,a.profile_id,b.profile_id,a.accepted,a.continuation,ma.games_enabled AND mb.games_enabled,
 are_friends(a.profile_id,b.profile_id),expires_at,started_at,ends_at,final_until,coalesce(c.uid::text,''),
 coalesce(floor(extract(epoch FROM now()-w.started_at)/86400)::int+1,0),
 coalesce((extract(epoch FROM w.ends_at-w.started_at)/86400)::int,0)
 FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id JOIN weekly_match_member b ON b.match_id=w.id AND a.profile_id<>b.profile_id
 JOIN matching_settings ma ON ma.profile_id=a.profile_id JOIN matching_settings mb ON mb.profile_id=b.profile_id
 LEFT JOIN chat c ON c.id=w.chat_id WHERE w.id=$1 AND (a.profile_id=$2 OR $2=0) LIMIT 1`+suffix, mid, user).
		Scan(&m.Status, &m.Me, &m.Peer, &m.Accepted, &m.Continue, &m.BothGames, &m.Friends, &m.Expires, &m.Start, &m.End, &m.Final, &m.Chat, &m.Day, &m.Days)
	return m, err
}
func (m match) close(ctx context.Context, tx pgx.Tx, status string, o *options) error {
	_, e := tx.Exec(ctx, `UPDATE weekly_match SET status=$2,closed_at=now() WHERE id=$1 AND closed_at IS NULL`, m.ID, status)
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE weekly_match_member SET reserved=false WHERE match_id=$1`, m.ID); e != nil {
		return e
	}
	if m.Status == "pending" {
		_, e = tx.Exec(ctx, `UPDATE matching_settings SET next_at=now()+make_interval(hours=>$3)
 WHERE profile_id IN($1,$2) AND auto_rematch AND frequency<>'manual'`, m.Me, m.Peer, o.values["rematch_cooldown_hours"])
	}
	return e
}
func (m match) safe(ctx context.Context, tx pgx.Tx) bool {
	var ok bool
	return adult(ctx, tx, m.Me) && adult(ctx, tx, m.Peer) && tx.QueryRow(ctx, "SELECT NOT is_blocked($1,$2)", m.Me, m.Peer).Scan(&ok) == nil && ok
}
func (m match) advance(ctx context.Context, tx pgx.Tx, o *options) error {
	if !m.safe(ctx, tx) {
		return m.close(ctx, tx, "cancelled", o)
	}
	if m.Status == "pending" {
		return m.close(ctx, tx, "expired", o)
	}
	if m.Status == "final" || !time.Now().Before(*m.Final) {
		return m.close(ctx, tx, "completed", o)
	}
	_, e := tx.Exec(ctx, "UPDATE weekly_match SET status='final' WHERE id=$1", m.ID)
	return e
}
func (m match) accept(ctx context.Context, tx pgx.Tx, o *options) error {
	if m.Status == "active" || m.Accepted {
		return nil
	}
	if m.Status != "pending" || !time.Now().Before(m.Expires) || m.Friends || !m.safe(ctx, tx) || !o.pair(m.Me, m.Peer, "weekly_match_enabled") {
		return forbidden
	}
	if _, e := tx.Exec(ctx, "UPDATE weekly_match_member SET accepted=true WHERE match_id=$1 AND profile_id=$2", m.ID, m.Me); e != nil {
		return e
	}
	var both bool
	if e := tx.QueryRow(ctx, "SELECT bool_and(accepted) FROM weekly_match_member WHERE match_id=$1", m.ID).Scan(&both); e != nil || !both {
		return e
	}
	room, e := repository.WeeklyChat(ctx, tx, m.Me, m.Peer)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE weekly_match SET status='active',chat_id=$2,started_at=now(),
 ends_at=now()+make_interval(hours=>$3), final_until=now()+make_interval(hours=>$4) WHERE id=$1`,
		m.ID, room, o.values["duration_days"]*24, o.values["duration_days"]*24+o.values["final_completion_hours"])
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE matching_settings SET next_at=now()+`+period+` WHERE profile_id IN($1,$2)`, m.Me, m.Peer)
	return e
}
func (m match) finish(ctx context.Context, tx pgx.Tx, o *options, yes bool) error {
	if m.Status != "final" || m.Continue != nil || !time.Now().Before(*m.Final) || !m.safe(ctx, tx) {
		return stale
	}
	if _, e := tx.Exec(ctx, "UPDATE weekly_match_member SET continuation=$3 WHERE match_id=$1 AND profile_id=$2", m.ID, m.Me, yes); e != nil {
		return e
	}
	if yes {
		var both bool
		if e := tx.QueryRow(ctx, "SELECT count(*)=2 FROM weekly_match_member WHERE match_id=$1 AND continuation", m.ID).Scan(&both); e != nil || !both {
			return e
		}
		if e := repository.WeeklyFriends(ctx, tx, m.Me, m.Peer); e != nil {
			return e
		}
	}
	return m.close(ctx, tx, "completed", o)
}
func (s *Service) act(ctx context.Context, id int64, o *options, in input) error {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	switch in.Action {
	case "request":
		e = request(ctx, tx, id, o)
	case "unblock":
		if !helpers.IsUUID(in.ID) {
			return invalid
		}
		_, e = tx.Exec(ctx, "DELETE FROM profile_block WHERE owner_id=$1 AND target_id=(SELECT id FROM profile WHERE uid=$2)", id, in.ID)
	default:
		m, err := readMatch(ctx, tx, in.ID, id, true)
		if err != nil {
			return err
		}
		switch in.Action {
		case "accept":
			e = m.accept(ctx, tx, o)
		case "decline", "cancel":
			if m.Status != "pending" && m.Status != "active" && m.Status != "final" {
				return stale
			}
			status := "cancelled"
			if m.Status == "pending" {
				status = "declined"
			}
			e = m.close(ctx, tx, status, o)
		case "block":
			_, e = tx.Exec(ctx, "INSERT INTO profile_block VALUES($1,$2) ON CONFLICT DO NOTHING", id, m.Peer)
			if e == nil {
				e = cancelPair(ctx, tx, id, m.Peer, o)
			}
		case "report":
			reason := strings.TrimSpace(in.Reason)
			if len([]rune(reason)) < 1 || len([]rune(reason)) > 500 {
				return invalid
			}
			_, e = tx.Exec(ctx, "INSERT INTO weekly_report(match_id,profile_id,reason) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", m.ID, id, reason)
		case "friend", "finish":
			e = m.finish(ctx, tx, o, in.Action == "friend")
		case "task", "start", "submit":
			e = m.play(ctx, tx, o, in)
		default:
			return invalid
		}
	}
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func cancelPair(ctx context.Context, tx pgx.Tx, id, peer int64, o *options) error {
	var mid string
	e := tx.QueryRow(ctx, `SELECT a.match_id::text FROM weekly_match_member a JOIN weekly_match_member b USING(match_id)
 WHERE a.profile_id=$1 AND b.profile_id=$2 AND a.reserved`, id, peer).Scan(&mid)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	m, e := readMatch(ctx, tx, mid, id, true)
	if e != nil {
		return e
	}
	return m.close(ctx, tx, "cancelled", o)
}
func award(ctx context.Context, tx pgx.Tx, id, key string, n int) error {
	_, e := tx.Exec(ctx, "INSERT INTO weekly_match_xp VALUES($1,$2,$3) ON CONFLICT DO NOTHING", id, key, n)
	return e
}
