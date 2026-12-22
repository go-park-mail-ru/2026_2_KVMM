package profile

import (
	"context"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/socialprivacy"
)

type directoryStore interface {
	profileStore
	popularProfilesRepository
	ReadProfilesByIDs(context.Context, []int64) ([]domain.Profile, error)
	ReadProfilesByUIDs(context.Context, []string) ([]domain.Profile, error)
}

// Directory shares one visibility policy across search, public profiles and internal RPCs.
type Directory struct {
	directoryStore
	privacy *socialprivacy.UseCase
}

func NewDirectory(store directoryStore, privacy *socialprivacy.UseCase) *Directory {
	return &Directory{directoryStore: store, privacy: privacy}
}

func (r *Directory) ProjectPublicProfile(ctx context.Context, profile domain.Profile, viewerID int64, preview string) (domain.Profile, error) {
	return r.privacy.ProjectPublicProfile(ctx, profile, viewerID, preview)
}

func (r *Directory) ListPopular(ctx context.Context, cursor string, limit int) ([]domain.Profile, string, bool, error) {
	profiles, next, more, err := r.directoryStore.ListPopular(ctx, cursor, limit)
	if err != nil {
		return nil, "", false, err
	}
	viewer, _ := domain.PrivacyViewerFromContext(ctx)
	visible, err := r.privacy.VisibleProfiles(ctx, profiles, viewer.ID, viewer.Preview)
	if err != nil {
		return nil, "", false, err
	}
	out := make([]domain.Profile, 0, len(visible))
	for _, item := range visible {
		if !item.InteractionDisabled {
			out = append(out, item.Profile)
		}
	}
	return out, next, more, nil
}

// ReadVisibleProfilesByIDs возвращает данные с применённой политикой приватности.
func (r *Directory) ReadVisibleProfilesByIDs(ctx context.Context, ids []int64, viewerID int64, preview string) ([]domain.VisibleProfile, error) {
	profiles, err := r.ReadProfilesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return r.privacy.VisibleProfiles(ctx, profiles, viewerID, preview)
}

// ReadVisibleProfilesByUIDs возвращает результаты поиска с правилами видимости.
func (r *Directory) ReadVisibleProfilesByUIDs(ctx context.Context, uids []string, viewerID int64, preview string) ([]domain.VisibleProfile, error) {
	profiles, err := r.ReadProfilesByUIDs(ctx, uids)
	if err != nil {
		return nil, err
	}
	return r.privacy.VisibleProfiles(ctx, profiles, viewerID, preview)
}
