package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pashagolub/pgxmock/v4"
)

func TestCommentPagination(t *testing.T) {
	ctx := context.Background()
	pool := newMockPool(t)
	repo := NewPostRepository(pool, postTestProfileService{})
	if _, err := repo.ListComments(ctx, "post", "!", 1); !errors.Is(err, ErrInvalidCommentCursor) {
		t.Fatalf("invalid cursor: %v", err)
	}
	pool.ExpectQuery("SELECT id FROM post").WithArgs("post").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(10)))
	pool.ExpectQuery("SELECT id, author_id").WithArgs(int64(10), int64(0), 2).WillReturnRows(pgxmock.NewRows([]string{"id", "author_id", "comment_text", "created_at"}).AddRow(int64(9), int64(1), "first", time.Now()).AddRow(int64(8), int64(2), "second", time.Now()))
	pool.ExpectQuery("SELECT cm.comment_id").WithArgs([]int64{9}).WillReturnRows(pgxmock.NewRows([]string{"comment_id", "uid", "file_name", "file_size"}))
	result, err := repo.ListComments(ctx, "post", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Comments) != 1 || result.Comments[0].Text != "first" || result.Comments[0].Author.Nickname != "Alice" || !result.HasMore || result.NextCursor == "" {
		t.Fatalf("unexpected page: %+v", result)
	}
	pool.ExpectQuery("SELECT id FROM post").WithArgs("post").WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(10)))
	pool.ExpectQuery("SELECT id, author_id").WithArgs(int64(10), int64(9), 2).WillReturnRows(pgxmock.NewRows([]string{"id", "author_id", "comment_text", "created_at"}).AddRow(int64(8), int64(2), "second", time.Now()))
	pool.ExpectQuery("SELECT cm.comment_id").WithArgs([]int64{8}).WillReturnRows(pgxmock.NewRows([]string{"comment_id", "uid", "file_name", "file_size"}))
	next, err := repo.ListComments(ctx, "post", result.NextCursor, 1)
	if err != nil || len(next.Comments) != 1 || next.Comments[0].Text != "second" || next.HasMore {
		t.Fatalf("unexpected next page: %+v, %v", next, err)
	}
	if err := pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
