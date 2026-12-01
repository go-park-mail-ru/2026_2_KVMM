package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

var testPNG = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}

func TestAvatarRepositoryCreateListAndDelete(t *testing.T) {
	ctx := context.Background()
	mediaDir := t.TempDir()
	mock := newMockPool(t)
	repository := NewAvatarRepository(mock, mediaDir, "/api/media/")
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	uid := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}

	mock.ExpectBegin()
	mock.ExpectExec(queryPattern(avatarLockQuery)).WithArgs("profile-avatar:7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(queryPattern(avatarProfileExistsQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(queryPattern(avatarCountQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(queryPattern(createMediaQuery)).WithArgs(gomockAnyString{}).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "created_at"}).AddRow(int64(9), uid, createdAt))
	mock.ExpectExec(queryPattern(createProfileAvatarQuery)).WithArgs(int64(7), int64(9)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	avatar, err := repository.Create(ctx, 7, domain.UploadAvatarRequest{Data: testPNG})
	if err != nil || avatar.ID != 9 || !strings.HasPrefix(avatar.URL, "/api/media/avatars/") || !strings.HasSuffix(avatar.URL, ".png") {
		t.Fatalf("Create() = %+v, %v", avatar, err)
	}
	if _, err := os.Stat(filepath.Join(mediaDir, strings.TrimPrefix(avatar.URL, "/api/media/"))); err != nil {
		t.Fatalf("Create() did not save media file: %v", err)
	}

	mock.ExpectQuery(queryPattern(listAvatarsQuery)).WithArgs(int64(7)).WillReturnRows(
		pgxmock.NewRows([]string{"id", "uid", "media_path", "created_at"}).AddRow(int64(9), uid, "/api/media/avatars/test.png", createdAt),
	)
	list, err := repository.List(ctx, 7)
	if err != nil || len(list.Avatars) != 1 || list.Avatars[0].URL != "/api/media/avatars/test.png" {
		t.Fatalf("List() = %+v, %v", list, err)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(readAvatarForDeleteQuery)).WithArgs(int64(7), avatar.UID).WillReturnRows(pgxmock.NewRows([]string{"media_id"}).AddRow(int64(9)))
	mock.ExpectExec(queryPattern(deleteProfileAvatarQuery)).WithArgs(int64(7), int64(9)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectExec(queryPattern(deleteMediaQuery)).WithArgs(int64(9)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	if err := repository.DeleteByUID(ctx, 7, " "+avatar.UID+" "); err != nil {
		t.Fatalf("DeleteByUID() = %v", err)
	}
}

func TestAvatarRepositoryValidationAndErrors(t *testing.T) {
	ctx := context.Background()
	repository := NewAvatarRepository(newMockPool(t), t.TempDir(), "/media")
	for _, request := range []domain.UploadAvatarRequest{{}, {Data: []byte("text")}, {Data: make([]byte, domain.MaxAvatarSize+1)}} {
		if _, err := repository.Create(ctx, 7, request); !errors.Is(err, ErrInvalidAvatar) {
			t.Errorf("Create(%d bytes) error = %v", len(request.Data), err)
		}
	}
	if _, err := repository.Create(ctx, 0, domain.UploadAvatarRequest{Data: testPNG}); !errors.Is(err, ErrInvalidAvatar) {
		t.Fatalf("Create(invalid profile) error = %v", err)
	}
	if _, err := repository.List(ctx, 0); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("List(invalid profile) error = %v", err)
	}
	if err := repository.DeleteByUID(ctx, 0, ""); !errors.Is(err, ErrAvatarNotFound) {
		t.Fatalf("DeleteByUID(invalid) error = %v", err)
	}
	if err := repository.Delete(ctx, 0, 0); !errors.Is(err, ErrAvatarNotFound) {
		t.Fatalf("Delete(invalid) error = %v", err)
	}
	if extension, ok := avatarExtension([]byte("text")); ok || extension != "" {
		t.Fatalf("avatarExtension(text) = %q, %t", extension, ok)
	}
	if name, err := randomAvatarName(".jpg"); err != nil || !strings.HasSuffix(name, ".jpg") || len(name) != 36 {
		t.Fatalf("randomAvatarName() = %q, %v", name, err)
	}
	if !errors.Is(normalizeAvatarError(pgx.ErrNoRows), ErrAvatarNotFound) {
		t.Fatal("normalizeAvatarError(no rows) must return not found")
	}
}

// gomockAnyString implements pgxmock.Argument without introducing a mock framework in repository tests.
type gomockAnyString struct{}

func (gomockAnyString) Match(value any) bool { _, ok := value.(string); return ok }
