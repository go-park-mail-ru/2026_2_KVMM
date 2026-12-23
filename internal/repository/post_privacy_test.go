package repository

import (
	"context"
	"errors"
	"testing"

	"kvmm/internal/domain"
)

type visiblePostProfiles struct {
	postTestProfileService
	viewer  int64
	preview string
	blocked bool
	err     error
}

func (s *visiblePostProfiles) GetVisibleProfilesByIDs(_ context.Context, ids []int64, viewer int64, preview string) ([]domain.VisibleProfile, error) {
	s.viewer, s.preview = viewer, preview
	if s.err != nil {
		return nil, s.err
	}
	name := "Имя"
	return []domain.VisibleProfile{{Profile: domain.Profile{ID: ids[0], UID: "uid", Nickname: "ник", ProfileName: &name}, SurnameHidden: true, InteractionDisabled: s.blocked, BlockedByMe: s.blocked}}, nil
}
func TestPostAuthorRespectsHiddenName(t *testing.T) {
	id := int64(1)
	service := &visiblePostProfiles{}
	repo := NewPostRepository(nil, service)
	posts := []domain.Post{{AuthorProfileID: &id}}
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 7, Preview: "friend"})
	if err := repo.attachPostAuthors(ctx, posts); err != nil {
		t.Fatal(err)
	}
	if service.viewer != 7 || service.preview != "friend" || posts[0].Author.Name != "ник" {
		t.Fatalf("post=%+v service=%+v", posts[0], service)
	}
	service.err = errors.New("privacy unavailable")
	if err := repo.attachPostAuthors(ctx, posts); err == nil {
		t.Fatal("privacy error must not fall back to unfiltered profiles")
	}
}
