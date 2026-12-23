package social

import (
	"context"
	"kvmm/internal/domain"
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
	if e = tx.MarkActive(ctx, id); e != nil {
		return nil, e
	}
	history, e := tx.MatchHistory(ctx, id)
	if e != nil {
		return nil, e
	}
	out := object{"history": history}
	if mid == "" {
		if mid, e = tx.ReservedMatch(ctx, id); e != nil {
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
		if m.Status != "pending" || o.pair(m.Me, m.Peer, "settings") {
			card, err := m.view(ctx, tx, o)
			if err != nil {
				return nil, err
			}
			out["match"] = card
		}
	}
	return out, tx.Commit(ctx)
}
func (m match) view(ctx context.Context, tx domain.SocialTransaction, o *options) (object, error) {
	data, e := tx.MatchView(ctx, m.Me, m.Peer, m.ID, m.Day, o.pair(m.Me, m.Peer, "settings"))
	if e != nil {
		return nil, e
	}
	peer, days, xp, tasks, mine, blocked := data.Peer, data.Days, data.XP, data.Tasks, data.Mine, data.Blocked
	run, best := streak(days, min(m.Day, m.Days+1))
	out := object{"id": m.ID, "status": m.Status, "peer": peer, "chat": m.Chat, "accepted": m.Accepted, "friends": m.Friends,
		"expires": m.Expires, "ends": m.End, "final_until": m.Final, "day": min(m.Day, m.Days), "duration": m.Days,
		"days": days, "streak": run, "best": best, "xp": xp, "tasks": tasks, "task_done": mine, "blocked": blocked, "voted": m.Continue != nil}
	round := 0
	if m.Status == "active" {
		round = m.Day
	}
	open := m.available(o, round)
	if open && round > 0 {
		day, err := m.dayView(ctx, tx)
		if err != nil {
			return nil, err
		}
		out["daily"] = day
	} else if open || m.Status == "completed" || m.Status == "final" {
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
