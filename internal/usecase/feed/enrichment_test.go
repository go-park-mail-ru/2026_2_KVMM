package feed

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"
	"kvmm/internal/domain"
	feedmock "kvmm/internal/mocks/feed"
)

type enrichedFeed struct {
	*feedmock.MockpostRepository
	failure                     string
	attachments, likes, reposts int
}

func (r *enrichedFeed) AttachPostAttachments(_ context.Context, _ []domain.Post) error {
	r.attachments++
	if r.failure == "files" {
		return errors.New("files")
	}
	return nil
}
func (r *enrichedFeed) AttachLikeStats(_ context.Context, _ []domain.Post, _ int64) error {
	r.likes++
	if r.failure == "likes" {
		return errors.New("likes")
	}
	return nil
}
func (r *enrichedFeed) AttachRepostStats(_ context.Context, _ []domain.Post, _ int64) error {
	r.reposts++
	if r.failure == "reposts" {
		return errors.New("reposts")
	}
	return nil
}
func TestFeedEnrichmentAndErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := &enrichedFeed{MockpostRepository: feedmock.NewMockpostRepository(ctrl)}
	u := New(repo)
	ctx := context.Background()
	posts := []domain.Post{{ID: 1}}
	repo.EXPECT().ReadFeedPosts(ctx, int64(0), 10).Return(posts, int64(0), false, nil)
	if got, err := u.List(ctx, 0, 10); err != nil || len(got.Posts) != 1 || repo.attachments != 1 || repo.likes != 1 || repo.reposts != 1 {
		t.Fatalf("feed=%+v err=%v repo=%+v", got, err, repo)
	}
	for _, failure := range []string{"files", "likes", "reposts"} {
		t.Run(failure, func(t *testing.T) {
			repo.failure = failure
			repo.EXPECT().ReadFeedPosts(ctx, int64(0), 10).Return(posts, int64(0), false, nil)
			if _, err := u.List(ctx, 0, 10); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}
