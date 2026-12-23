package feed

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	feedmock "kvmm/internal/mocks/feed"
	sessionmock "kvmm/internal/mocks/session"
	sessionusecase "kvmm/internal/usecase/session"
)

type feedRepositoryWithLikesAndParents struct {
	*feedmock.MockpostRepository
	*feedmock.MocklikeStatsReader
	*feedmock.MockpostParentsReader
}

func TestList(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := feedmock.NewMockpostRepository(ctrl)
	posts.EXPECT().ReadFeedPosts(gomock.Any(), int64(1), 10).Return([]domain.Post{{ID: 1}}, int64(2), true, nil)
	response, err := New(posts).List(context.Background(), 1, 10)
	if err != nil || len(response.Posts) != 1 || response.NextCursor != 2 || !response.HasMore {
		t.Fatalf("List() = %+v, %v", response, err)
	}
}

func TestListError(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := feedmock.NewMockpostRepository(ctrl)
	posts.EXPECT().ReadFeedPosts(gomock.Any(), int64(0), 10).Return(nil, int64(0), false, errors.New("database unavailable"))
	if _, err := New(posts).List(context.Background(), 0, 10); err == nil {
		t.Fatal("List() expected error")
	}
}

func TestListByUIDWithViewerStatsAndParents(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := feedmock.NewMockpostRepository(ctrl)
	likes := feedmock.NewMocklikeStatsReader(ctrl)
	parents := feedmock.NewMockpostParentsReader(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	repository := feedRepositoryWithLikesAndParents{posts, likes, parents}
	useCase := New(repository, sessionusecase.New(session))
	ctx := context.Background()
	post := domain.Post{ID: 1}
	parent := domain.Post{ID: 2}
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	posts.EXPECT().ReadFeedPostsByUUID(gomock.Any(), "cursor", 10).Return([]domain.Post{post}, "next", true, nil)
	likes.EXPECT().AttachLikeStats(gomock.Any(), []domain.Post{post}, int64(7)).Return(nil)
	parents.EXPECT().ReadPostParents(gomock.Any(), []domain.Post{post}).Return([]domain.Post{parent}, nil)
	likes.EXPECT().AttachLikeStats(gomock.Any(), []domain.Post{parent}, int64(7)).Return(nil)
	response, err := useCase.ListByUID(ctx, "cursor", 10, "session")
	if err != nil || len(response.Parents) != 1 || response.NextCursorUID != "next" || !response.HasMore {
		t.Fatalf("ListByUID() = %+v, %v", response, err)
	}
}
