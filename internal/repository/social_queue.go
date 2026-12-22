package repository

import (
	"context"
	"errors"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
)

const socialEligibleAge = "extract(year from age(current_date, birthday)) BETWEEN 18 AND 120"

func (t *socialTransaction) AdultMessage(ctx context.Context, id int64) (string, bool, error) {
	var msg string
	err := t.tx.QueryRow(ctx, socialAdultMessageQuery, id).Scan(&msg)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return msg, err == nil, err
}
func (t *socialTransaction) TrySchedulerLock(ctx context.Context) (bool, error) {
	var locked bool
	err := t.tx.QueryRow(ctx, socialTrySchedulerLockQuery).Scan(&locked)
	return locked, normalizeSocialError(err)
}
func (t *socialTransaction) ExpiredMatches(ctx context.Context) ([]string, error) {
	rows, err := t.tx.Query(ctx, socialExpiredMatchesQuery)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
func (t *socialTransaction) ClearSkipped(ctx context.Context) error {
	_, err := t.tx.Exec(ctx, socialClearSkippedQuery)
	return err
}
func (t *socialTransaction) Candidates(ctx context.Context, max int) ([]domain.SocialCandidate, error) {
	rows, err := t.tx.Query(ctx, socialCandidatesQuery, max)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.SocialCandidate])
}
func (t *socialTransaction) RotateCandidates(ctx context.Context, ids []int64) error {
	_, err := t.tx.Exec(ctx, socialRotateCandidatesQuery, ids)
	return err
}
func (t *socialTransaction) AllowedCandidates(ctx context.Context, id int64, ids []int64, days int) ([]int64, error) {
	rows, err := t.tx.Query(ctx, socialAllowedCandidatesQuery, id, ids, days)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}
func (t *socialTransaction) CreateOffer(ctx context.Context, hours int, ids []int64) error {
	_, err := t.tx.Exec(ctx, socialCreateOfferQuery, hours, ids)
	return err
}
func (t *socialTransaction) PendingMatch(ctx context.Context, id int64) (string, bool, error) {
	var mid string
	err := t.tx.QueryRow(ctx, socialPendingMatchQuery, id).Scan(&mid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return mid, err == nil, err
}
func (t *socialTransaction) RequestMatch(ctx context.Context, id int64, max int) (bool, error) {
	tag, err := t.tx.Exec(ctx, socialRequestMatchQuery, id, max)
	return tag.RowsAffected() == 1, err
}

func (t *socialTransaction) ScheduleOffer(ctx context.Context, a, b int64) error {
	_, err := t.tx.Exec(ctx, socialScheduleOfferQuery, a, b)
	return err
}

const (
	socialAdultMessageQuery = `SELECT CASE
 WHEN ` + socialEligibleAge + ` THEN ''
 WHEN birthday IS NULL THEN 'Укажите дату рождения в профиле.'
 WHEN birthday > current_date OR extract(year from age(current_date, birthday)) > 120
   THEN 'Проверьте дату рождения в профиле: возраст должен быть не больше 120 лет.'
 ELSE 'Участие доступно с 18 лет.' END
 FROM profile WHERE id=$1 AND deleted_at IS NULL`
	socialTrySchedulerLockQuery = "SELECT pg_try_advisory_xact_lock(79754,13)"
	socialExpiredMatchesQuery   = `SELECT id::text FROM weekly_match WHERE closed_at IS NULL AND
 ((status='pending' AND expires_at<=now()) OR (status='active' AND ends_at<=now()) OR (status='final' AND final_until<=now())
 OR EXISTS(SELECT FROM weekly_match_member m JOIN profile p ON p.id=m.profile_id WHERE match_id=weekly_match.id
 AND (p.deleted_at IS NOT NULL OR birthday IS NULL OR NOT (` + socialEligibleAge + `)))) ORDER BY id LIMIT 50 FOR UPDATE SKIP LOCKED`
	socialClearSkippedQuery = `UPDATE matching_settings SET next_at=now()+` + socialPeriod + `,skip_next=false,requested_at=NULL
 WHERE enabled AND NOT paused AND skip_next AND next_at<=now() AND (frequency<>'manual' OR requested_at IS NOT NULL)
 AND NOT EXISTS(SELECT FROM weekly_match_member WHERE profile_id=matching_settings.profile_id AND reserved)`
	socialCandidatesQuery = `SELECT m.profile_id,mode,goal,pace,extract(epoch FROM now()-m.updated_at)::float8,
 last_active>now()-interval '2 days',CASE WHEN use_interests THEN ARRAY(
 SELECT lower(interest_name) FROM profile_interest i WHERE i.profile_id=p.id AND deleted_at IS NULL) ELSE ARRAY[]::text[] END
 FROM matching_settings m JOIN profile p ON p.id=m.profile_id
 WHERE m.enabled AND NOT paused AND NOT skip_next AND p.deleted_at IS NULL AND ` + socialEligibleAge + `
 AND next_at<=now() AND (frequency<>'manual' OR requested_at IS NOT NULL)
 AND NOT EXISTS(SELECT FROM weekly_match_member WHERE profile_id=p.id AND reserved)
 AND (SELECT count(*) FROM weekly_match_member a JOIN weekly_match w ON w.id=a.match_id
 WHERE profile_id=p.id AND w.created_at>now()-interval '7 days')<$1
 AND NOT EXISTS(SELECT FROM weekly_match_member a JOIN weekly_match w ON w.id=a.match_id
 WHERE profile_id=p.id AND w.started_at>now()-interval '7 days')
 ORDER BY next_at,m.profile_id LIMIT 128 FOR UPDATE OF m SKIP LOCKED`
	socialRotateCandidatesQuery  = `UPDATE matching_settings SET next_at=now()+interval '30 seconds' WHERE profile_id=ANY($1)`
	socialAllowedCandidatesQuery = `SELECT b FROM unnest($2::bigint[]) b WHERE NOT is_blocked($1,b)
 AND NOT EXISTS(SELECT FROM profile_relationship WHERE (profile_id_master,profile_id_slave) IN (($1,b),(b,$1))
 AND deleted_at IS NULL AND relationships_status='accepted')
 AND NOT EXISTS(SELECT FROM weekly_match_member x JOIN weekly_match_member y USING(match_id)
 JOIN weekly_match w ON w.id=x.match_id WHERE x.profile_id=$1 AND y.profile_id=b AND w.created_at>now()-make_interval(days=>$3))`
	socialCreateOfferQuery = `WITH offer AS (INSERT INTO weekly_match(expires_at) VALUES(now()+make_interval(hours=>$1)) RETURNING id)
 INSERT INTO weekly_match_member(match_id,profile_id) SELECT id,p FROM offer,unnest($2::bigint[]) p`
	socialPendingMatchQuery = `SELECT w.id::text FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id WHERE a.profile_id=$1 AND w.status='pending' FOR UPDATE OF w`
	socialRequestMatchQuery = `UPDATE matching_settings SET requested_at=now(),next_at=least(next_at,now()),last_active=now()
 WHERE profile_id=$1 AND enabled AND NOT paused AND next_at<=now()+interval '30 seconds'
 AND (requested_at IS NULL OR requested_at<now()-interval '1 minute')
 AND NOT EXISTS(SELECT FROM weekly_match_member WHERE profile_id=$1 AND reserved)
 AND (SELECT count(*) FROM weekly_match_member a JOIN weekly_match w ON w.id=a.match_id WHERE profile_id=$1 AND w.created_at>now()-interval '7 days')<$2`
	socialScheduleOfferQuery = `UPDATE matching_settings SET requested_at=NULL,next_at=now()+` + socialPeriod + ` WHERE profile_id IN($1,$2)`
)
