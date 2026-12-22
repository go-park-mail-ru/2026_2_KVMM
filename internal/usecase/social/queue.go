package social

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
)

const eligibleAge = "extract(year from age(current_date, birthday)) BETWEEN 18 AND 120"

func adult(ctx context.Context, tx pgx.Tx, id int64) bool {
	return checkAdult(ctx, tx, id) == nil
}

func checkAdult(ctx context.Context, tx pgx.Tx, id int64) error {
	var message string
	err := tx.QueryRow(ctx, `SELECT CASE
 WHEN `+eligibleAge+` THEN ''
 WHEN birthday IS NULL THEN 'Укажите дату рождения в профиле.'
 WHEN birthday > current_date OR extract(year from age(current_date, birthday)) > 120
   THEN 'Проверьте дату рождения в профиле: возраст должен быть не больше 120 лет.'
 ELSE 'Участие доступно с 18 лет.' END
 FROM profile WHERE id=$1 AND deleted_at IS NULL`, id).Scan(&message)
	if errors.Is(err, pgx.ErrNoRows) {
		return forbidden
	}
	if err != nil {
		return err
	}
	if message != "" {
		return problem{Kind: domain.SocialInvalid, Message: message}
	}
	return nil
}

const period = `CASE frequency WHEN 'monthly' THEN interval '1 month' WHEN 'fortnight' THEN interval '14 days' ELSE interval '7 days' END`

func (s *Service) tick(ctx context.Context) error {
	o := s.conf.Load()
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var locked bool
	if e = tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(79754,13)").Scan(&locked); e != nil || !locked {
		return e
	}
	rows, e := tx.Query(ctx, `SELECT id::text FROM weekly_match WHERE closed_at IS NULL AND
 ((status='pending' AND expires_at<=now()) OR (status='active' AND ends_at<=now()) OR (status='final' AND final_until<=now())
 OR EXISTS(SELECT FROM weekly_match_member m JOIN profile p ON p.id=m.profile_id WHERE match_id=weekly_match.id
 AND (p.deleted_at IS NOT NULL OR birthday IS NULL OR NOT (`+eligibleAge+`)))) ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED`)
	if e != nil {
		return e
	}
	ids, e := pgx.CollectRows(rows, pgx.RowTo[string])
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
	if _, e = tx.Exec(ctx, `UPDATE matching_settings SET next_at=now()+`+period+`,skip_next=false,requested_at=NULL
 WHERE enabled AND NOT paused AND skip_next AND next_at<=now() AND (frequency<>'manual' OR requested_at IS NOT NULL)
 AND NOT EXISTS(SELECT FROM weekly_match_member WHERE profile_id=matching_settings.profile_id AND reserved)`); e != nil {
		return e
	}
	// A bounded queue, rotated by next_at. Use the same eligibility criteria on both sides.
	rows, e = tx.Query(ctx, `SELECT m.profile_id,mode,goal,pace,extract(epoch FROM now()-m.updated_at)::float8,
 last_active>now()-interval '2 days',CASE WHEN use_interests THEN ARRAY(
 SELECT lower(interest_name) FROM profile_interest i WHERE i.profile_id=p.id AND deleted_at IS NULL) ELSE ARRAY[]::text[] END
 FROM matching_settings m JOIN profile p ON p.id=m.profile_id
 WHERE m.enabled AND NOT paused AND NOT skip_next AND p.deleted_at IS NULL AND `+eligibleAge+`
 AND next_at<=now() AND (frequency<>'manual' OR requested_at IS NOT NULL)
 AND NOT EXISTS(SELECT FROM weekly_match_member WHERE profile_id=p.id AND reserved)
 AND (SELECT count(*) FROM weekly_match_member a JOIN weekly_match w ON w.id=a.match_id
 WHERE profile_id=p.id AND w.created_at>now()-interval '7 days')<$1
 AND NOT EXISTS(SELECT FROM weekly_match_member a JOIN weekly_match w ON w.id=a.match_id
 WHERE profile_id=p.id AND w.started_at>now()-interval '7 days')
 ORDER BY next_at,m.profile_id LIMIT 128 FOR UPDATE OF m SKIP LOCKED`, o.values["max_offers_per_week"])
	if e != nil {
		return e
	}
	queue, e := pgx.CollectRows(rows, pgx.RowToStructByPos[candidate])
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
		if _, e = tx.Exec(ctx, `UPDATE matching_settings SET next_at=now()+interval '30 seconds' WHERE profile_id=ANY($1)`, candidates); e != nil {
			return e
		}
		if e = pair(ctx, tx, pool, o); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

type candidate struct {
	ID               int64
	Mode, Goal, Pace string
	Wait             float64
	Recent           bool
	Interests        []string
}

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
func pair(ctx context.Context, tx pgx.Tx, pool []candidate, o *options) error {
	// At most eight anchor queries against an indexed and bounded candidate set per pass.
	for tries := 0; len(pool) > 1 && tries < 8; tries++ {
		a := pool[0]
		pool = pool[1:]
		ids := []int64{}
		for _, c := range pool {
			ids = append(ids, c.ID)
		}
		rows, e := tx.Query(ctx, `SELECT b FROM unnest($2::bigint[]) b WHERE NOT is_blocked($1,b)
 AND NOT EXISTS(SELECT FROM profile_relationship WHERE (profile_id_master,profile_id_slave) IN (($1,b),(b,$1))
 AND deleted_at IS NULL AND relationships_status='accepted')
 AND NOT EXISTS(SELECT FROM weekly_match_member x JOIN weekly_match_member y USING(match_id)
 JOIN weekly_match w ON w.id=x.match_id WHERE x.profile_id=$1 AND y.profile_id=b AND w.created_at>now()-make_interval(days=>$3))`, a.ID, ids, o.values["repeat_pair_cooldown_days"])
		if e != nil {
			return e
		}
		allowed := map[int64]bool{}
		for rows.Next() {
			var id int64
			if e = rows.Scan(&id); e != nil {
				rows.Close()
				return e
			}
			allowed[id] = true
		}
		if e = rows.Err(); e != nil {
			return e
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
		_, e = tx.Exec(ctx, `WITH offer AS (INSERT INTO weekly_match(expires_at) VALUES(now()+make_interval(hours=>$1)) RETURNING id)
 INSERT INTO weekly_match_member(match_id,profile_id) SELECT id,p FROM offer,unnest($2::bigint[]) p`, o.values["offer_ttl_hours"], []int64{a.ID, b.ID})
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE matching_settings SET requested_at=NULL,next_at=now()+`+period+` WHERE profile_id IN($1,$2)`, a.ID, b.ID); e != nil {
			return e
		}
	}
	return nil
}
func cancelOffer(ctx context.Context, tx pgx.Tx, id int64, o *options) error {
	var mid string
	err := tx.QueryRow(ctx, `SELECT w.id::text FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id WHERE a.profile_id=$1 AND w.status='pending' FOR UPDATE OF w`, id).Scan(&mid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := readMatch(ctx, tx, mid, id, true)
	if err != nil {
		return err
	}
	return m.close(ctx, tx, "declined", o)
}
func request(ctx context.Context, tx pgx.Tx, id int64, o *options) error {
	if !o.flag(id, "settings") {
		return forbidden
	}
	if err := checkAdult(ctx, tx, id); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE matching_settings SET requested_at=now(),next_at=least(next_at,now()),last_active=now()
 WHERE profile_id=$1 AND enabled AND NOT paused AND next_at<=now()+interval '30 seconds'
 AND (requested_at IS NULL OR requested_at<now()-interval '1 minute')
 AND NOT EXISTS(SELECT FROM weekly_match_member WHERE profile_id=$1 AND reserved)
 AND (SELECT count(*) FROM weekly_match_member a JOIN weekly_match w ON w.id=a.match_id WHERE profile_id=$1 AND w.created_at>now()-interval '7 days')<$2`, id, o.values["max_offers_per_week"])
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return problem{Kind: domain.SocialRateLimited, Message: "Пока нельзя запросить новое знакомство. Проверьте участие и срок следующего подбора."}
	}
	return nil
}
