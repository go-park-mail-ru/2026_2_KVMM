package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/domain"
)

func TestPostAttachmentEnrichment(t *testing.T) {
	ctx := context.Background()
	pool := newMockPool(t)
	repo := NewPostRepository(pool, nil)
	if err := repo.AttachPostAttachments(ctx, nil); err != nil {
		t.Fatal(err)
	}
	posts := []domain.Post{{ID: 1}, {ID: 1}, {ID: 2}}
	rows := pgxmock.NewRows([]string{"id", "uid", "name", "size"}).AddRow(int64(1), "abc", "photo.png", int64(42)).AddRow(int64(2), "def", "file.pdf", int64(99))
	pool.ExpectQuery(queryPattern(listPostAttachmentsQuery)).WithArgs([]int64{1, 1, 2}).WillReturnRows(rows)
	if err := repo.AttachPostAttachments(ctx, posts); err != nil {
		t.Fatal(err)
	}
	for _, p := range posts {
		if len(p.Attachments) != 1 || p.MediaCount != 1 || p.Attachments[0].URL != "/api/attachments/"+p.Attachments[0].UID {
			t.Fatalf("post=%+v", p)
		}
	}
	pool.ExpectQuery(queryPattern(listPostAttachmentsQuery)).WithArgs([]int64{1}).WillReturnError(errors.New("query"))
	if err := repo.AttachPostAttachments(ctx, posts[:1]); err == nil {
		t.Fatal("expected query error")
	}
}
func TestUpdatePostsWithFiles(t *testing.T) {
	ctx := context.Background()
	pool := newMockPool(t)
	repo := NewPostRepository(pool, postTestProfileService{})
	text := "updated"
	const uid = "post-uid"
	params := UpdatePostParams{PostText: &text, AttachmentOwnerID: 7, AttachmentUIDs: []string{"file"}}
	for _, community := range []bool{false, true} {
		query := updatePostByUUIDQuery
		author := int64(1)
		if community {
			query = updateCommunityPostByUUIDQuery
			author = 2
		}
		pool.ExpectBegin()
		pool.ExpectQuery(queryPattern(query)).WithArgs(text, uid, author).WillReturnRows(postRows(10))
		pool.ExpectQuery(queryPattern(countPostMediaQuery)).WithArgs(int64(10)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))
		pool.ExpectQuery(queryPattern(claimAttachmentQuery)).WithArgs("file", int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "name", "size"}).AddRow(int64(3), "file", "photo.png", int64(42)))
		pool.ExpectExec(queryPattern(insertPostMediaQuery)).WithArgs(int64(10), int64(3)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
		pool.ExpectCommit()
		var post domain.Post
		var err error
		if community {
			post, err = repo.UpdateCommunityPostByUUID(ctx, uid, author, params)
		} else {
			post, err = repo.UpdateByUUID(ctx, uid, author, params)
		}
		if err != nil || post.ID != 10 {
			t.Fatalf("community=%v post=%+v err=%v", community, post, err)
		}
	}
	pool.ExpectBegin()
	pool.ExpectQuery(queryPattern(updatePostByUUIDQuery)).WithArgs(text, uid, int64(1)).WillReturnRows(postRows(10))
	pool.ExpectQuery(queryPattern(countPostMediaQuery)).WithArgs(int64(10)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(5))
	pool.ExpectRollback()
	if _, err := repo.UpdateByUUID(ctx, uid, 1, params); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("limit=%v", err)
	}
}
