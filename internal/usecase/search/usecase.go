package search

import (
	"context"
	"errors"
	"kvmm/internal/domain"
	sessionusecase "kvmm/internal/usecase/session"
	"strings"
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
	ReadVisibleProfiles func(context.Context, []string, int64, string) ([]domain.VisibleProfile, error)
	Sessions            *sessionusecase.UseCase
}

func New(r Repository) *UseCase { return &UseCase{Repository: r} }

func (u *UseCase) Profiles(ctx context.Context, q string, from, l int, privacy ...string) (domain.SearchProfilesResponse, error) {
	docs, next, more, e := u.Repository.SearchProfiles(ctx, q, from, l)
	if e != nil {
		return domain.SearchProfilesResponse{}, e
	}
	out := domain.SearchProfilesResponse{Query: q, Profiles: []domain.ShortProfile{}, Limit: l, HasMore: more, NextCursor: next}
	out.Profiles = docs
	if u.ReadVisibleProfiles != nil {
		var viewer int64
		preview := ""
		if len(privacy) > 0 && privacy[0] != "" && u.Sessions != nil {
			if id, _, err := u.Sessions.Read(privacy[0]); err == nil {
				viewer = id
			}
		}
		if len(privacy) > 1 {
			preview = privacy[1]
		}
		uids := make([]string, 0, len(docs))
		for _, doc := range docs {
			uids = append(uids, doc.UID)
		}
		visible, err := u.ReadVisibleProfiles(ctx, uids, viewer, preview)
		if err != nil {
			return domain.SearchProfilesResponse{}, err
		}
		byUID := make(map[string]domain.VisibleProfile, len(visible))
		for _, item := range visible {
			byUID[item.Profile.UID] = item
		}
		out.Profiles = make([]domain.ShortProfile, 0, len(docs))
		for _, doc := range docs {
			item, ok := byUID[doc.UID]
			if !ok || item.InteractionDisabled {
				continue
			}
			if item.ProfileNameHidden {
				doc.ProfileName = nil
			}
			if item.SurnameHidden {
				doc.Surname = nil
			}
			if item.PatronymicHidden {
				doc.Patronymic = nil
			}
			if item.ProfileNameHidden || item.SurnameHidden || item.PatronymicHidden {
				text := doc.Nickname + " "
				for _, v := range []*string{doc.ProfileName, doc.Surname, doc.Patronymic} {
					if v != nil {
						text += *v + " "
					}
				}
				if !strings.Contains(strings.ToLower(text), strings.ToLower(q)) {
					continue
				}
			}
			if len(item.Profile.AvatarURLs) > 0 && item.Profile.AvatarURLs[0] != "" {
				avatar := item.Profile.AvatarURLs[0]
				doc.AvatarURL = &avatar
			}
			out.Profiles = append(out.Profiles, doc)
		}
		return out, nil
	}
	return domain.SearchProfilesResponse{}, errors.New("profile privacy is unavailable")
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
