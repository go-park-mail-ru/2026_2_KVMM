package repository

import (
	"context"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/domain"
)

func TestCommentAuthorsReceiveViewer(t *testing.T) {
	pool := newMockPool(t)
	profiles := &visiblePostProfiles{blocked: true}
	repo := NewPostRepository(pool, profiles)
	pool.ExpectQuery("SELECT id FROM post").WithArgs("post").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(10)))
	pool.ExpectQuery("SELECT id, author_id").WithArgs(int64(10), int64(0), 11).WillReturnRows(pgxmock.NewRows([]string{"id", "author_id", "comment_text", "created_at"}).AddRow(int64(9), int64(1), "text", time.Now()))
	pool.ExpectQuery("SELECT cm.comment_id").WithArgs([]int64{9}).WillReturnRows(pgxmock.NewRows([]string{"comment_id", "uid", "file_name", "file_size"}))
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 7, Preview: "friend"})
	result, err := repo.ListComments(ctx, "post", "", 10)
	if err != nil || profiles.viewer != 7 || profiles.preview != "friend" || len(result.Comments) != 1 || result.Comments[0].Author.Surname != nil || !result.Comments[0].Author.InteractionDisabled || !result.Comments[0].Author.BlockedByMe {
		t.Fatalf("result=%+v profiles=%+v err=%v", result, profiles, err)
	}
}
