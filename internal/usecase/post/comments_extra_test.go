package post

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"
	"kvmm/internal/domain"
	postmock "kvmm/internal/mocks/post"
	sessionmock "kvmm/internal/mocks/session"
	sessionusecase "kvmm/internal/usecase/session"
)

type commentFileRepo struct {
	*commentTestRepository
	author int64
	text   string
	files  []string
	limit  int
}

func (r *commentFileRepo) CreateCommentWithAttachments(_ context.Context, _ string, id int64, text string, files []string) error {
	r.author = id
	r.text = text
	r.files = files
	return nil
}
func (r *commentFileRepo) ListComments(_ context.Context, _, _ string, limit int) (domain.CommentsResponse, error) {
	r.limit = limit
	return domain.CommentsResponse{}, nil
}
func TestCommentFilesAndPagination(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := &commentFileRepo{commentTestRepository: &commentTestRepository{MockpostRepository: postmock.NewMockpostRepository(ctrl)}}
	sessions := sessionmock.NewMockSessionReader(ctrl)
	u := New(repo, sessionusecase.New(sessions))
	ctx := context.Background()
	for _, tc := range []struct{ input, want int }{{0, 20}, {51, 20}, {5, 5}} {
		if _, err := u.Comments(ctx, "uid", "", tc.input); err != nil || repo.limit != tc.want {
			t.Fatalf("limit=%d got=%d err=%v", tc.input, repo.limit, err)
		}
	}
	sessions.EXPECT().Read("s").Return(int64(7), "csrf", nil).Times(2)
	sessions.EXPECT().ValidateCSRF("s", "csrf").Return(nil).Times(2)
	if err := u.CreateCommentWithAttachments(ctx, "s", "csrf", "uid", strings.Repeat("я", 257), []string{"f"}); !errors.Is(err, ErrInvalidComment) {
		t.Fatalf("long=%v", err)
	}
	if err := u.CreateCommentWithAttachments(ctx, "s", "csrf", "uid", " text ", []string{"f"}); err != nil || repo.author != 7 || repo.text != "text" || len(repo.files) != 1 {
		t.Fatalf("comment=%+v err=%v", repo, err)
	}
	without := New(postmock.NewMockpostRepository(ctrl), nil)
	if _, err := without.Comments(ctx, "uid", "", 5); !errors.Is(err, ErrCommentsUnavailable) {
		t.Fatalf("list unsupported=%v", err)
	}
	if err := without.CreateCommentWithAttachments(ctx, "", "", "uid", "", []string{"f"}); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("auth=%v", err)
	}
}
