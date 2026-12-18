package search

import (
	"context"
	"kvmm/internal/domain"
)

type Repository interface {
	SearchProfiles(context.Context, string, int, int) ([]domain.ShortProfile, string, bool, error)
	SearchCommunities(context.Context, string, int, int) ([]domain.Community, string, bool, error)
	IndexProfile(context.Context, domain.Profile) error
	IndexCommunity(context.Context, domain.Community) error
	IndexProfiles(context.Context, []domain.Profile) error
	IndexCommunities(context.Context, []domain.Community) error
	ResetIndex(context.Context, string) error
	DeleteDocument(context.Context, string, string) error
}
type UseCase struct {
	Repository
	ReadProfiles func(context.Context, []string) ([]domain.Profile, error)
}

func New(r Repository) *UseCase { return &UseCase{Repository: r} }

func (u *UseCase) Profiles(ctx context.Context, q string, from, l int) (domain.SearchProfilesResponse, error) {
	docs, next, more, e := u.Repository.SearchProfiles(ctx, q, from, l)
	if e != nil {
		return domain.SearchProfilesResponse{}, e
	}
	out := domain.SearchProfilesResponse{Query: q, Profiles: []domain.ShortProfile{}, Limit: l, HasMore: more, NextCursor: next}
	out.Profiles = docs
	if u.ReadProfiles != nil && len(out.Profiles) > 0 {
		uids := make([]string, 0, len(out.Profiles))
		for _, profile := range out.Profiles {
			uids = append(uids, profile.UID)
		}
		profiles, err := u.ReadProfiles(ctx, uids)
		if err != nil {
			return domain.SearchProfilesResponse{}, err
		}
		avatars := make(map[string]string, len(profiles))
		for _, profile := range profiles {
			if len(profile.AvatarURLs) > 0 {
				avatars[profile.UID] = profile.AvatarURLs[0]
			}
		}
		for i := range out.Profiles {
			if avatar := avatars[out.Profiles[i].UID]; avatar != "" {
				out.Profiles[i].AvatarURL = &avatar
			}
		}
	}
	return out, nil
}

func (u *UseCase) Communities(ctx context.Context, q string, from, l int) (domain.SearchCommunitiesResponse, error) {
	docs, next, more, e := u.Repository.SearchCommunities(ctx, q, from, l)
	if e != nil {
		return domain.SearchCommunitiesResponse{}, e
	}
	out := domain.SearchCommunitiesResponse{Query: q, Communities: []domain.Community{}, Limit: l, HasMore: more, NextCursor: next}
	out.Communities = docs
	return out, nil
}
