package repository

import (
	"context"

	"kvmm/internal/domain"
)

// SocialPrivacyRepository загружает настройки приватности группы профилей.
type SocialPrivacyRepository struct{ pool dbPool }

func NewSocialPrivacyRepository(pool dbPool) *SocialPrivacyRepository {
	return &SocialPrivacyRepository{pool: pool}
}

const readSocialPrivacyPoliciesQuery = `SELECT p.uid::text,p.id=$1,are_friends(p.id,$1),is_blocked(p.id,$1),EXISTS(SELECT FROM profile_block WHERE owner_id=$1 AND target_id=p.id),p.nickname,
 date_part('year',age(current_date,p.birthday))::int,COALESCE(to_jsonb(v)-'profile_id'-'updated_at','{}'::jsonb)
 FROM profile p LEFT JOIN profile_privacy v ON p.id=v.profile_id WHERE p.uid=ANY($2::uuid[]) AND p.deleted_at IS NULL`

func (r *SocialPrivacyRepository) Policies(ctx context.Context, viewer int64, ids []string) ([]domain.SocialPrivacyPolicy, error) {
	rows, err := r.pool.Query(ctx, readSocialPrivacyPoliciesQuery, viewer, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var policies []domain.SocialPrivacyPolicy
	for rows.Next() {
		var p domain.SocialPrivacyPolicy
		if err := rows.Scan(&p.UID, &p.Owner, &p.Friend, &p.Blocked, &p.Mine, &p.Nickname, &p.Age, &p.Visibility); err != nil {
			return nil, err
		}
		policies = append(policies, p)
	}
	return policies, rows.Err()
}
