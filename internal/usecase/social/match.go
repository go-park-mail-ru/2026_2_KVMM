package social

import (
	"context"

	"time"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

type match domain.SocialMatch

func readMatch(ctx context.Context, tx domain.SocialTransaction, mid string, user int64, lock bool) (match, error) {
	if !helpers.IsUUID(mid) {
		return match{ID: mid}, invalid
	}
	m, err := tx.Match(ctx, mid, user, lock)
	return match(m), err
}
func (m match) close(ctx context.Context, tx domain.SocialTransaction, status string, o *options) error {
	if err := tx.CloseMatch(ctx, m.ID, status); err != nil {
		return err
	}
	if err := tx.ReleaseMatch(ctx, m.ID); err != nil {
		return err
	}
	if m.Status == "pending" {
		return tx.ScheduleRematch(ctx, m.Me, m.Peer, o.values["rematch_cooldown_hours"])
	}
	return nil
}
func (m match) safe(ctx context.Context, tx domain.SocialTransaction) bool {
	if !adult(ctx, tx, m.Me) || !adult(ctx, tx, m.Peer) {
		return false
	}
	ok, err := tx.IsUnblocked(ctx, m.Me, m.Peer)
	return err == nil && ok
}
func (m match) advance(ctx context.Context, tx domain.SocialTransaction, o *options) error {
	if !m.safe(ctx, tx) {
		return m.close(ctx, tx, "cancelled", o)
	}
	if m.Status == "pending" {
		return m.close(ctx, tx, "expired", o)
	}
	if m.Status == "final" || !time.Now().Before(*m.Final) {
		return m.close(ctx, tx, "completed", o)
	}
	return tx.SetFinal(ctx, m.ID)
}
func (m match) accept(ctx context.Context, tx domain.SocialTransaction, o *options) error {
	if m.Status == "active" || m.Accepted {
		return nil
	}
	if m.Status != "pending" || !time.Now().Before(m.Expires) || m.Friends || !m.safe(ctx, tx) || !o.pair(m.Me, m.Peer, "settings") {
		return forbidden
	}
	if e := tx.AcceptMatch(ctx, m.ID, m.Me); e != nil {
		return e
	}
	if both, e := tx.BothAccepted(ctx, m.ID); e != nil || !both {
		return e
	}
	room, e := tx.WeeklyChat(ctx, m.Me, m.Peer)
	if e != nil {
		return e
	}
	if e = tx.ActivateMatch(ctx, m.ID, room, o.values["duration_days"]*24, o.values["duration_days"]*24+o.values["final_completion_hours"]); e != nil {
		return e
	}
	return tx.SchedulePair(ctx, m.Me, m.Peer)
}
func (m match) finish(ctx context.Context, tx domain.SocialTransaction, o *options, yes bool) error {
	if m.Status != "final" || m.Continue != nil || !time.Now().Before(*m.Final) || !m.safe(ctx, tx) {
		return stale
	}
	if e := tx.SetContinuation(ctx, m.ID, m.Me, yes); e != nil {
		return e
	}
	if yes {
		if both, e := tx.BothContinue(ctx, m.ID); e != nil || !both {
			return e
		}
		if e := tx.WeeklyFriends(ctx, m.Me, m.Peer); e != nil {
			return e
		}
	}
	return m.close(ctx, tx, "completed", o)
}
func (s *Service) act(ctx context.Context, id int64, o *options, in input) error {
	if in.Action == "block" {
		in.Target = "match"
		return s.safety(ctx, id, o, in)
	}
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
		e = tx.Unblock(ctx, id, in.ID)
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
		case "friend", "finish":
			e = m.finish(ctx, tx, o, in.Action == "friend")
		case "answer", "skip", "start", "submit":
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
func cancelPair(ctx context.Context, tx domain.SocialTransaction, id, peer int64, o *options) error {
	mid, found, e := tx.ReservedPair(ctx, id, peer)
	if e != nil {
		return e
	}
	if !found {
		return nil
	}
	m, e := readMatch(ctx, tx, mid, id, true)
	if e != nil {
		return e
	}
	return m.close(ctx, tx, "cancelled", o)
}
func award(ctx context.Context, tx domain.SocialTransaction, id, key string, n int) error {
	return tx.Award(ctx, id, key, n)
}
