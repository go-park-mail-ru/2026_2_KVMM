package social

import (
	"context"

	"kvmm/internal/domain"
)

func adult(ctx context.Context, tx domain.SocialTransaction, id int64) bool {
	return checkAdult(ctx, tx, id) == nil
}
func checkAdult(ctx context.Context, tx domain.SocialTransaction, id int64) error {
	message, found, err := tx.AdultMessage(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return forbidden
	}
	if message != "" {
		return problem{Kind: domain.SocialInvalid, Message: message}
	}
	return nil
}

func (s *Service) tick(ctx context.Context) error {
	o := s.conf.Load()
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	locked, e := tx.TrySchedulerLock(ctx)
	if e != nil || !locked {
		return e
	}
	ids, e := tx.ExpiredMatches(ctx)
	if e != nil {
		return e
	}
	for _, mid := range ids {
		m, e := readMatch(ctx, tx, mid, 0, true)
		if e != nil {
			return e
		}
		if e = m.advance(ctx, tx, o); e != nil {
			return e
		}
	}
	if e = tx.ClearSkipped(ctx); e != nil {
		return e
	}
	queue, e := tx.Candidates(ctx, o.values["max_offers_per_week"])
	if e != nil {
		return e
	}
	pool := []candidate{}
	for _, c := range queue {
		if o.flag(c.ID, "settings") {
			pool = append(pool, c)
		}
	}
	if len(queue) > 0 {
		candidates := []int64{}
		for _, c := range queue {
			candidates = append(candidates, c.ID)
		}
		// Avoid starvation when no partner is available or rollout excludes a queued account.
		if e = tx.RotateCandidates(ctx, candidates); e != nil {
			return e
		}
		if e = pair(ctx, tx, pool, o); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

type candidate = domain.SocialCandidate

func score(a, b candidate) float64 {
	common := 0
	set := map[string]bool{}
	for _, x := range a.Interests {
		set[x] = true
	}
	for _, x := range b.Interests {
		if set[x] {
			common++
		}
	}
	j := float64(common) / float64(max(1, len(a.Interests)+len(b.Interests)-common))
	value := j + float64(min(common, 5))*.04
	switch a.Mode {
	case "mixed":
		value = 1 - abs(j-.5)*2
	case "surprise":
		value = .5 - j*.35
	}
	if a.Goal == b.Goal {
		value += .2
	}
	if a.Pace == b.Pace {
		value += .3
	}
	if b.Recent {
		value += .1
	}
	return value + min(b.Wait/604800, .25)
}
func abs(n float64) float64 {
	if n < 0 {
		return -n
	}
	return n
}
func pair(ctx context.Context, tx domain.SocialTransaction, pool []candidate, o *options) error {
	// At most eight anchor queries against an indexed and bounded candidate set per pass.
	for tries := 0; len(pool) > 1 && tries < 8; tries++ {
		a := pool[0]
		pool = pool[1:]
		ids := []int64{}
		for _, c := range pool {
			ids = append(ids, c.ID)
		}
		eligible, e := tx.AllowedCandidates(ctx, a.ID, ids, o.values["repeat_pair_cooldown_days"])
		if e != nil {
			return e
		}
		allowed := map[int64]bool{}
		for _, id := range eligible {
			allowed[id] = true
		}
		pos := -1
		best := -1.0
		for i, b := range pool {
			if allowed[b.ID] {
				v := score(a, b) + score(b, a)
				if v > best {
					best = v
					pos = i
				}
			}
		}
		if pos < 0 {
			continue
		}
		b := pool[pos]
		pool = append(pool[:pos], pool[pos+1:]...)
		if e = tx.CreateOffer(ctx, o.values["offer_ttl_hours"], []int64{a.ID, b.ID}); e != nil {
			return e
		}
		if e = tx.ScheduleOffer(ctx, a.ID, b.ID); e != nil {
			return e
		}
	}
	return nil
}
func cancelOffer(ctx context.Context, tx domain.SocialTransaction, id int64, o *options) error {
	mid, found, err := tx.PendingMatch(ctx, id)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}
	m, err := readMatch(ctx, tx, mid, id, true)
	if err != nil {
		return err
	}
	return m.close(ctx, tx, "declined", o)
}
func request(ctx context.Context, tx domain.SocialTransaction, id int64, o *options) error {
	if !o.flag(id, "settings") {
		return forbidden
	}
	if err := checkAdult(ctx, tx, id); err != nil {
		return err
	}
	updated, err := tx.RequestMatch(ctx, id, o.values["max_offers_per_week"])
	if err != nil {
		return err
	}
	if !updated {
		return problem{Kind: domain.SocialRateLimited, Message: "Пока нельзя запросить новое знакомство. Проверьте участие и срок следующего подбора."}
	}
	return nil
}
