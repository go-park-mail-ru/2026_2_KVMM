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

type commentTestRepository struct {
	*postmock.MockpostRepository
	author int64
	text   string
	calls  int
}

func (r *commentTestRepository) CreateComment(_ context.Context, _ string, author int64, text string) error {
	r.author = author
	r.text = text
	r.calls++
	return nil
}
func (r *commentTestRepository) ListComments(context.Context, string, string, int) (domain.CommentsResponse, error) {
	return domain.CommentsResponse{}, nil
}

func TestCreateCommentValidationAndAuthorization(t *testing.T) {
	ctrl := gomock.NewController(t)
	repo := &commentTestRepository{MockpostRepository: postmock.NewMockpostRepository(ctrl)}
	session := sessionmock.NewMockSessionReader(ctrl)
	u := New(repo, sessionusecase.New(session))
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(3)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	for _, text := range []string{"  ", strings.Repeat("я", 257)} {
		if err := u.CreateComment(context.Background(), "session", "csrf", "post", text); !errors.Is(err, ErrInvalidComment) {
			t.Fatalf("invalid text: %v", err)
		}
	}
	if err := u.CreateComment(context.Background(), "session", "csrf", "post", " привет "); err != nil {
		t.Fatal(err)
	}
	if repo.calls != 1 || repo.author != 7 || repo.text != "привет" {
		t.Fatalf("comment not normalized or wrong author: %+v", repo)
	}
}
