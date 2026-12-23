package repository

import (
	"context"
	"errors"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
)

type SocialRepository struct{ pool dbPool }

func NewSocialRepository(pool dbPool) *SocialRepository { return &SocialRepository{pool: pool} }
func (r *SocialRepository) Begin(ctx context.Context) (domain.SocialTransaction, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return &socialTransaction{tx: tx}, nil
}

type socialTransaction struct{ tx pgx.Tx }

func (t *socialTransaction) Commit(ctx context.Context) error   { return t.tx.Commit(ctx) }
func (t *socialTransaction) Rollback(ctx context.Context) error { return t.tx.Rollback(ctx) }
func (t *socialTransaction) LockMatch(ctx context.Context, id string) error {
	_, err := t.tx.Exec(ctx, socialLockMatchQuery, id)
	return err
}
func (t *socialTransaction) Match(ctx context.Context, id string, user int64, lock bool) (domain.SocialMatch, error) {
	m := domain.SocialMatch{ID: id}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF w"
	}
	err := t.tx.QueryRow(ctx, socialMatchQuery+suffix, id, user).Scan(&m.Status, &m.Me, &m.Peer, &m.Accepted, &m.Continue, &m.BothGames, &m.Friends, &m.Expires, &m.Start, &m.End, &m.Final, &m.Chat, &m.Day, &m.Days)
	return m, normalizeSocialError(err)
}
func (t *socialTransaction) CloseMatch(ctx context.Context, id, status string) error {
	_, err := t.tx.Exec(ctx, socialCloseMatchQuery, id, status)
	return err
}
func (t *socialTransaction) ReleaseMatch(ctx context.Context, id string) error {
	_, err := t.tx.Exec(ctx, socialReleaseMatchQuery, id)
	return err
}
func (t *socialTransaction) ScheduleRematch(ctx context.Context, a, b int64, hours int) error {
	_, err := t.tx.Exec(ctx, socialScheduleRematchQuery, a, b, hours)
	return err
}
func (t *socialTransaction) IsUnblocked(ctx context.Context, a, b int64) (bool, error) {
	var ok bool
	err := t.tx.QueryRow(ctx, socialIsUnblockedQuery, a, b).Scan(&ok)
	return ok, normalizeSocialError(err)
}
func (t *socialTransaction) SetFinal(ctx context.Context, id string) error {
	_, err := t.tx.Exec(ctx, socialSetFinalQuery, id)
	return err
}
func (t *socialTransaction) AcceptMatch(ctx context.Context, id string, user int64) error {
	_, err := t.tx.Exec(ctx, socialAcceptMatchQuery, id, user)
	return err
}
func (t *socialTransaction) BothAccepted(ctx context.Context, id string) (bool, error) {
	var both bool
	err := t.tx.QueryRow(ctx, socialBothAcceptedQuery, id).Scan(&both)
	return both, normalizeSocialError(err)
}
func (t *socialTransaction) WeeklyChat(ctx context.Context, a, b int64) (int64, error) {
	room, err := WeeklyChat(ctx, t.tx, a, b)
	return room, normalizeSocialError(err)
}
func (t *socialTransaction) ActivateMatch(ctx context.Context, id string, room int64, hours, finalHours int) error {
	_, err := t.tx.Exec(ctx, socialActivateMatchQuery, id, room, hours, finalHours)
	return err
}

const socialPeriod = `CASE frequency WHEN 'monthly' THEN interval '1 month' WHEN 'fortnight' THEN interval '14 days' ELSE interval '7 days' END`

func (t *socialTransaction) SchedulePair(ctx context.Context, a, b int64) error {
	_, err := t.tx.Exec(ctx, socialSchedulePairQuery, a, b)
	return err
}
func (t *socialTransaction) SetContinuation(ctx context.Context, id string, user int64, yes bool) error {
	_, err := t.tx.Exec(ctx, socialSetContinuationQuery, id, user, yes)
	return err
}
func (t *socialTransaction) BothContinue(ctx context.Context, id string) (bool, error) {
	var both bool
	err := t.tx.QueryRow(ctx, socialBothContinueQuery, id).Scan(&both)
	return both, normalizeSocialError(err)
}
func (t *socialTransaction) WeeklyFriends(ctx context.Context, a, b int64) error {
	return normalizeSocialError(WeeklyFriends(ctx, t.tx, a, b))
}
func (t *socialTransaction) Unblock(ctx context.Context, id int64, uid string) error {
	_, err := t.tx.Exec(ctx, socialUnblockQuery, id, uid)
	return err
}
func (t *socialTransaction) ReservedPair(ctx context.Context, id, peer int64) (string, bool, error) {
	var mid string
	err := t.tx.QueryRow(ctx, socialReservedPairQuery, id, peer).Scan(&mid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	return mid, err == nil, err
}
func (t *socialTransaction) Award(ctx context.Context, id, key string, n int) error {
	_, err := t.tx.Exec(ctx, socialAwardQuery, id, key, n)
	return err
}
func (t *socialTransaction) ProfileID(ctx context.Context, uid string) (int64, error) {
	var id int64
	err := t.tx.QueryRow(ctx, socialProfileIDQuery, uid).Scan(&id)
	return id, normalizeSocialError(err)
}
func (t *socialTransaction) LockScheduler(ctx context.Context) error {
	_, err := t.tx.Exec(ctx, socialLockSchedulerQuery)
	return err
}
func (t *socialTransaction) LockPair(ctx context.Context, key string) error {
	_, err := t.tx.Exec(ctx, socialLockPairQuery, key)
	return err
}
func (t *socialTransaction) BlockProfile(ctx context.Context, id, peer int64) error {
	_, err := t.tx.Exec(ctx, socialBlockProfileQuery, id, peer)
	return err
}
func (t *socialTransaction) CancelRelationship(ctx context.Context, id, peer int64) error {
	_, err := t.tx.Exec(ctx, socialCancelRelationshipQuery, id, peer)
	return err
}

const (
	socialLockMatchQuery = "SELECT id FROM weekly_match WHERE id=$1 FOR UPDATE"
	socialMatchQuery     = `SELECT w.status,a.profile_id,b.profile_id,a.accepted,a.continuation,ma.games_enabled AND mb.games_enabled,
 are_friends(a.profile_id,b.profile_id),expires_at,started_at,ends_at,final_until,coalesce(c.uid::text,''),
 coalesce(floor(extract(epoch FROM now()-w.started_at)/86400)::int+1,0),
 coalesce((extract(epoch FROM w.ends_at-w.started_at)/86400)::int,0)
 FROM weekly_match w JOIN weekly_match_member a ON a.match_id=w.id JOIN weekly_match_member b ON b.match_id=w.id AND a.profile_id<>b.profile_id
 JOIN matching_settings ma ON ma.profile_id=a.profile_id JOIN matching_settings mb ON mb.profile_id=b.profile_id
 LEFT JOIN chat c ON c.id=w.chat_id WHERE w.id=$1 AND (a.profile_id=$2 OR $2=0) LIMIT 1`
	socialCloseMatchQuery      = `UPDATE weekly_match SET status=$2,closed_at=now() WHERE id=$1 AND closed_at IS NULL`
	socialReleaseMatchQuery    = `UPDATE weekly_match_member SET reserved=false WHERE match_id=$1`
	socialScheduleRematchQuery = `UPDATE matching_settings SET next_at=now()+make_interval(hours=>$3)
 WHERE profile_id IN($1,$2) AND auto_rematch AND frequency<>'manual'`
	socialIsUnblockedQuery   = "SELECT NOT is_blocked($1,$2)"
	socialSetFinalQuery      = "UPDATE weekly_match SET status='final' WHERE id=$1"
	socialAcceptMatchQuery   = "UPDATE weekly_match_member SET accepted=true WHERE match_id=$1 AND profile_id=$2"
	socialBothAcceptedQuery  = "SELECT bool_and(accepted) FROM weekly_match_member WHERE match_id=$1"
	socialActivateMatchQuery = `UPDATE weekly_match SET status='active',chat_id=$2,started_at=now(),
 ends_at=now()+make_interval(hours=>$3), final_until=now()+make_interval(hours=>$4) WHERE id=$1`
	socialSchedulePairQuery    = `UPDATE matching_settings SET next_at=now()+` + socialPeriod + ` WHERE profile_id IN($1,$2)`
	socialSetContinuationQuery = "UPDATE weekly_match_member SET continuation=$3 WHERE match_id=$1 AND profile_id=$2"
	socialBothContinueQuery    = "SELECT count(*)=2 FROM weekly_match_member WHERE match_id=$1 AND continuation"
	socialUnblockQuery         = "DELETE FROM profile_block WHERE owner_id=$1 AND target_id=(SELECT id FROM profile WHERE uid=$2)"
	socialReservedPairQuery    = `SELECT a.match_id::text FROM weekly_match_member a JOIN weekly_match_member b USING(match_id)
 WHERE a.profile_id=$1 AND b.profile_id=$2 AND a.reserved`
	socialAwardQuery              = "INSERT INTO weekly_match_xp VALUES($1,$2,$3) ON CONFLICT DO NOTHING"
	socialProfileIDQuery          = "SELECT id FROM profile WHERE uid=$1 AND deleted_at IS NULL"
	socialLockSchedulerQuery      = "SELECT pg_advisory_xact_lock(79754,13)"
	socialLockPairQuery           = "SELECT pg_advisory_xact_lock(hashtextextended($1,0))"
	socialBlockProfileQuery       = "INSERT INTO profile_block VALUES($1,$2) ON CONFLICT DO NOTHING"
	socialCancelRelationshipQuery = "UPDATE profile_relationship SET deleted_at=now(),relationships_status='canceled',updated_at=now() WHERE (profile_id_master,profile_id_slave) IN (($1,$2),($2,$1)) AND deleted_at IS NULL"
)

func normalizeSocialError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrSocialNotFound
	}
	return err
}
