package socialprivacy

import (
	"context"

	"kvmm/internal/domain"
)

type policyRepository interface {
	Policies(context.Context, int64, []string) ([]domain.SocialPrivacyPolicy, error)
}

type UseCase struct{ policies policyRepository }

func New(policies policyRepository) *UseCase { return &UseCase{policies: policies} }

// CanView проверяет поле профиля для зрителя; отсутствие политики закрывает доступ.
func (u *UseCase) CanView(ctx context.Context, viewer int64, uid, preview, field string) (bool, error) {
	policies, err := u.policies.Policies(ctx, viewer, []string{uid})
	if err != nil {
		return false, err
	}
	if len(policies) == 0 {
		return false, nil
	}
	return policies[0].WithPreview(preview).CanView(field), nil
}

// ProjectShortProfiles применяет правила ко всем вложенным карточкам одним запросом.
func (u *UseCase) ProjectShortProfiles(ctx context.Context, viewer domain.PrivacyViewer, profiles []domain.ShortProfile) ([]domain.ShortProfile, error) {
	if len(profiles) == 0 {
		return profiles, nil
	}
	ids := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		ids = append(ids, profile.UID)
	}
	policies, err := u.policies.Policies(ctx, viewer.ID, ids)
	if err != nil {
		return nil, err
	}
	byUID := make(map[string]domain.SocialPrivacyPolicy, len(policies))
	for _, policy := range policies {
		byUID[policy.UID] = policy
	}
	out := make([]domain.ShortProfile, len(profiles))
	for i, profile := range profiles {
		policy, ok := byUID[profile.UID]
		if !ok {
			policy = domain.SocialPrivacyPolicy{Blocked: true}
		}
		out[i] = policy.ProjectShortProfile(profile, viewer.Preview)
	}
	return out, nil
}

func (u *UseCase) VisibleProfiles(ctx context.Context, profiles []domain.Profile, viewerID int64, preview string) ([]domain.VisibleProfile, error) {
	if len(profiles) == 0 {
		return []domain.VisibleProfile{}, nil
	}
	uids := make([]string, 0, len(profiles))
	for _, profile := range profiles {
		uids = append(uids, profile.UID)
	}
	policies, err := u.policies.Policies(ctx, viewerID, uids)
	if err != nil {
		return nil, err
	}
	byUID := make(map[string]domain.SocialPrivacyPolicy, len(policies))
	for _, policy := range policies {
		byUID[policy.UID] = policy
	}
	out := make([]domain.VisibleProfile, 0, len(profiles))
	for _, profile := range profiles {
		policy, ok := byUID[profile.UID]
		if !ok {
			policy = domain.SocialPrivacyPolicy{Blocked: true}
		}
		out = append(out, policy.ProjectProfile(profile, preview))
	}
	return out, nil
}

// ProjectPublicProfile применяет политику приватности к карточке профиля.
func (u *UseCase) ProjectPublicProfile(ctx context.Context, profile domain.Profile, viewerID int64, preview string) (domain.Profile, error) {
	policies, err := u.policies.Policies(ctx, viewerID, []string{profile.UID})
	if err != nil {
		return domain.Profile{}, err
	}
	policy := domain.SocialPrivacyPolicy{Blocked: true}
	if len(policies) > 0 {
		policy = policies[0]
	}
	return policy.ProjectProfile(profile, preview).Profile, nil
}
