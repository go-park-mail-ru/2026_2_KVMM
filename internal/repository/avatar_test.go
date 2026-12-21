package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

func TestDeleteAvatarByID(t *testing.T) {
	ctx := context.Background()
	pool := newMockPool(t)
	repo := NewAvatarRepository(pool, t.TempDir(), "/media")
	if err := repo.Delete(ctx, 0, 1); !errors.Is(err, ErrAvatarNotFound) {
		t.Fatalf("invalid=%v", err)
	}
	pool.ExpectBegin()
	pool.ExpectQuery(queryPattern(readAvatarForDeleteQuery)).WithArgs(int64(7), int64(8)).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(9)))
	pool.ExpectExec(queryPattern(deleteProfileAvatarQuery)).WithArgs(int64(7), int64(8)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectExec(queryPattern(deleteMediaQuery)).WithArgs(int64(9)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	pool.ExpectCommit()
	if err := repo.Delete(ctx, 7, 8); err != nil {
		t.Fatal(err)
	}
	pool.ExpectBegin()
	pool.ExpectQuery(queryPattern(readAvatarForDeleteQuery)).WithArgs(int64(7), int64(8)).WillReturnError(pgx.ErrNoRows)
	pool.ExpectRollback()
	if err := repo.Delete(ctx, 7, 8); !errors.Is(err, ErrAvatarNotFound) {
		t.Fatalf("missing=%v", err)
	}
}
