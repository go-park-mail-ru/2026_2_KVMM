package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/domain"
)

func TestStickerRepositoryPackLifecycle(t *testing.T) {
	ctx := context.Background()
	pool := newMockPool(t)
	repo := NewStickerRepository(pool)
	const uid = "pack"
	pool.ExpectBegin()
	pool.ExpectQuery(queryPattern(createStickerPackQuery)).WithArgs("Cats", 1).WillReturnRows(pgxmock.NewRows([]string{"id", "uid"}).AddRow(int64(4), uid))
	for i, path := range []string{"/one.png", "/two.png"} {
		pool.ExpectQuery(queryPattern(createStickerQuery)).WithArgs(int64(4), path, i).WillReturnRows(pgxmock.NewRows([]string{"uid", "path"}).AddRow(path, path))
	}
	pool.ExpectCommit()
	pack, err := repo.CreatePack(ctx, "Cats", []string{"/one.png", "/two.png"}, 1)
	if err != nil || len(pack.Stickers) != 2 || pack.CoverURL != "/two.png" {
		t.Fatalf("pack=%+v err=%v", pack, err)
	}
	pool.ExpectQuery(queryPattern(listStickerPacksQuery)).WithArgs(int64(7), false, true).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "name", "published", "cover", "installed"}).AddRow(int64(4), uid, "Cats", true, 1, true))
	pool.ExpectQuery(queryPattern(listStickersByPackIDsQuery)).WithArgs([]int64{4}).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "path", "description"}).AddRow(int64(4), "one", "/one.png", "").AddRow(int64(4), "two", "/two.png", "cat"))
	packs, err := repo.Packs(ctx, 7, false, true)
	if err != nil || len(packs) != 1 || len(packs[0].Stickers) != 2 || packs[0].CoverURL != "/two.png" {
		t.Fatalf("packs=%+v err=%v", packs, err)
	}
	pool.ExpectQuery(queryPattern(findPublishedStickerPackIDQuery)).WithArgs(uid).WillReturnError(pgx.ErrNoRows)
	if err = repo.Install(ctx, 7, uid); !errors.Is(err, ErrStickerNotFound) {
		t.Fatalf("missing=%v", err)
	}
	pool.ExpectQuery(queryPattern(findPublishedStickerPackIDQuery)).WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(4)))
	pool.ExpectExec(queryPattern(installStickerPackQuery)).WithArgs(int64(7), int64(4)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if err = repo.Install(ctx, 7, uid); err != nil {
		t.Fatal(err)
	}
	pool.ExpectExec(queryPattern(setStickerPackPublishedQuery)).WithArgs(uid, false).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err = repo.SetPublished(ctx, uid, false); !errors.Is(err, ErrStickerNotFound) {
		t.Fatalf("missing=%v", err)
	}
}
func TestMessageStickerEnrichment(t *testing.T) {
	ctx := context.Background()
	pool := newMockPool(t)
	repo := NewMessageRepository(pool)
	messages := []domain.Message{{ID: 1}, {ID: 1}, {ID: 2}}
	pool.ExpectQuery(queryPattern(listMessageStickersQuery)).WithArgs([]int64{1, 1, 2}).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "path", "description"}).AddRow(int64(1), "s", "/s.png", "cat"))
	if err := repo.AttachMessageStickers(ctx, messages); err != nil || messages[0].Sticker == nil || messages[1].Sticker == nil || messages[2].Sticker != nil {
		t.Fatalf("messages=%+v err=%v", messages, err)
	}
}
