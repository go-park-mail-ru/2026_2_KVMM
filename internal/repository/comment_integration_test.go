package repository

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestPostCommentsAsApplicationRole использует только отдельную тестовую базу.
func TestPostCommentsAsApplicationRole(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("POSTGRES_TEST_URL is not set; use an isolated test database as kvmm_app")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var role string
	if err := conn.QueryRow(ctx, "SELECT current_user").Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "kvmm_app" {
		t.Fatalf("test requires kvmm_app, got %q", role)
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var author int64
	var uid string
	if err := tx.QueryRow(ctx, `INSERT INTO profile(nickname,password_hash) VALUES ('comment_' || substring(gen_random_uuid()::text,1,20),'test') RETURNING id`).Scan(&author); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO post(author_profile_id,post_text) VALUES ($1,'post') RETURNING uid`, author).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	repo := NewPostRepository(tx, postTestProfileService{})
	if err := repo.CreateComment(ctx, uid, author, "первый комментарий"); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateComment(ctx, uid, author, "второй комментарий"); err != nil {
		t.Fatal(err)
	}
	page, err := repo.ListComments(ctx, uid, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Comments) != 1 || page.Comments[0].Text != "второй комментарий" || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("first page: %+v", page)
	}
	next, err := repo.ListComments(ctx, uid, page.NextCursor, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(next.Comments) != 1 || next.Comments[0].Text != "первый комментарий" || next.HasMore {
		t.Fatalf("second page: %+v", next)
	}
}
