package repository

import (
	"context"
	"errors"
	"io"
	"kvmm/internal/domain"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestAttachmentAccessIntegration(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL requires an isolated test database")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var role string
	if err = conn.QueryRow(ctx, "SELECT current_user").Scan(&role); err != nil || role != "kvmm_app" {
		t.Fatalf("role: %q, %v", role, err)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	profiles := make([]int64, 3)
	for i := range profiles {
		if err = tx.QueryRow(ctx, `INSERT INTO profile(nickname,password_hash) VALUES ('attach_' || substring(gen_random_uuid()::text,1,20),'test') RETURNING id`).Scan(&profiles[i]); err != nil {
			t.Fatal(err)
		}
	}
	var chatID, messageID int64
	if err = tx.QueryRow(ctx, `INSERT INTO chat DEFAULT VALUES RETURNING id`).Scan(&chatID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO chat_profile(chat_id,profile_id) VALUES($1,$2),($1,$3)`, chatID, profiles[0], profiles[1]); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `INSERT INTO message(chat_id,author_id,message_text) VALUES($1,$2,'test') RETURNING id`, chatID, profiles[0]).Scan(&messageID); err != nil {
		t.Fatal(err)
	}
	repo := NewAttachmentRepository(tx, t.TempDir())
	file, err := repo.Create(ctx, profiles[0], "тест.txt", strings.NewReader("private"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.Open(ctx, file.UID, profiles[1]); !errors.Is(err, ErrAttachmentNotFound) {
		t.Fatalf("unattached file visible to nonowner: %v", err)
	}
	nested, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = claimAttachments(ctx, nested, "message", messageID, profiles[0], []string{file.UID}); err != nil {
		t.Fatal(err)
	}
	if err = nested.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	opened, _, err := repo.Open(ctx, file.UID, profiles[1])
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(opened)
	opened.Close()
	if err != nil || string(content) != "private" {
		t.Fatalf("contents: %q %v", content, err)
	}
	if _, _, err = repo.Open(ctx, file.UID, profiles[2]); !errors.Is(err, ErrAttachmentNotFound) {
		t.Fatalf("other user sees private file: %v", err)
	}
	if _, _, err = repo.Open(ctx, file.UID, 0); !errors.Is(err, ErrAttachmentNotFound) {
		t.Fatalf("anonymous user sees private file: %v", err)
	}
	msgRepo := NewMessageRepository(tx)
	hidden := []domain.Message{{ID: messageID}}
	if err = msgRepo.AttachMessageAttachments(ctx, hidden, profiles[2]); err != nil || len(hidden[0].Attachments) != 0 {
		t.Fatalf("attachment metadata visible to outsider: %+v %v", hidden, err)
	}
	visible := []domain.Message{{ID: messageID}}
	if err = msgRepo.AttachMessageAttachments(ctx, visible, profiles[1]); err != nil || len(visible[0].Attachments) != 1 {
		t.Fatalf("participant cannot see attachment metadata: %+v %v", visible, err)
	}
	if _, err = tx.Exec(ctx, `UPDATE chat_profile SET deleted_at=NOW() WHERE chat_id=$1 AND profile_id=$2`, chatID, profiles[0]); err != nil {
		t.Fatal(err)
	}
	if _, _, err = repo.Open(ctx, file.UID, profiles[0]); !errors.Is(err, ErrAttachmentNotFound) {
		t.Fatalf("former participant sees attached file: %v", err)
	}

	nested, err = tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = claimAttachments(ctx, nested, "message", messageID, profiles[0], []string{file.UID}); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("file reused: %v", err)
	}
	_ = nested.Rollback(ctx)
	// Пользователь не может прикрепить файл, загруженный другим пользователем.
	staged, err := repo.Create(ctx, profiles[0], "post.txt", strings.NewReader("post"))
	if err != nil {
		t.Fatal(err)
	}
	nested, err = tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = claimAttachments(ctx, nested, "message", messageID, profiles[2], []string{staged.UID}); !errors.Is(err, ErrInvalidAttachment) {
		t.Fatalf("foreign upload claimed: %v", err)
	}
	_ = nested.Rollback(ctx)
	postRepo := NewPostRepository(tx, postTestProfileService{})
	text := "post"
	post, err := postRepo.Create(ctx, CreatePostParams{PostText: &text, AuthorProfileID: &profiles[0], AttachmentOwnerID: profiles[0], AttachmentUIDs: []string{staged.UID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(post.Attachments) != 1 || post.Attachments[0].UID != staged.UID {
		t.Fatalf("post attachments: %+v", post.Attachments)
	}
	opened, _, err = repo.Open(ctx, staged.UID, 0)
	if err != nil {
		t.Fatalf("published post attachment unavailable: %v", err)
	}
	opened.Close()
	commentFile, err := repo.Create(ctx, profiles[0], "comment.txt", strings.NewReader("comment"))
	if err != nil {
		t.Fatal(err)
	}
	if err = postRepo.CreateCommentWithAttachments(ctx, post.UID, profiles[0], "", []string{commentFile.UID}); err != nil {
		t.Fatal(err)
	}
	comments, err := postRepo.ListComments(ctx, post.UID, "", 10)
	if err != nil || len(comments.Comments) != 1 || len(comments.Comments[0].Attachments) != 1 {
		t.Fatalf("comment attachments: %+v, %v", comments, err)
	}
	opened, _, err = repo.Open(ctx, commentFile.UID, 0)
	if err != nil {
		t.Fatalf("comment attachment unavailable: %v", err)
	}
	opened.Close()

	var communityID int64
	if err = tx.QueryRow(ctx, `INSERT INTO community(community_name,bio) VALUES('attachment test','') RETURNING id`).Scan(&communityID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO community_member(profile_id,community_id,role) VALUES($1,$2,'owner')`, profiles[1], communityID); err != nil {
		t.Fatal(err)
	}
	pendingFile, err := repo.Create(ctx, profiles[0], "pending.txt", strings.NewReader("pending"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = postRepo.CreateSuggestedCommunityPost(ctx, CreateSuggestedCommunityPostParams{PostText: &text, AuthorProfileID: profiles[0], SuggestedCommunityID: communityID, AttachmentUIDs: []string{pendingFile.UID}})
	if err != nil {
		t.Fatal(err)
	}
	for _, viewer := range []int64{profiles[0], profiles[1]} {
		opened, _, err = repo.Open(ctx, pendingFile.UID, viewer)
		if err != nil {
			t.Fatalf("pending attachment for authorized viewer: %v", err)
		}
		opened.Close()
	}
	if _, _, err = repo.Open(ctx, pendingFile.UID, profiles[2]); !errors.Is(err, ErrAttachmentNotFound) {
		t.Fatalf("outsider sees pending attachment: %v", err)
	}

}
