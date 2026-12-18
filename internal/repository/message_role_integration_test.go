package repository

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestMessageLocksAsApplicationRole проверяет права реальной роли на ответ и пересылку.
func TestMessageLocksAsApplicationRole(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set; use an isolated test database as kvmm_app")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, databaseURL)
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

	var profileID, chatID, messageID int64
	var chatUID, messageUID string
	if err := tx.QueryRow(ctx, `INSERT INTO profile (nickname, password_hash)
		VALUES ('lock_' || substring(gen_random_uuid()::text, 1, 24), 'test') RETURNING id`).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO chat DEFAULT VALUES RETURNING id, uid`).Scan(&chatID, &chatUID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO chat_profile (profile_id, chat_id) VALUES ($1, $2)`, profileID, chatID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `INSERT INTO message (chat_id, author_id, message_text)
		VALUES ($1, $2, 'test') RETURNING id, uid`, chatID, profileID).Scan(&messageID, &messageUID); err != nil {
		t.Fatal(err)
	}
	// Проверяем те же столбцы, которые используются при изменении сообщения.
	var edited string
	if err := tx.QueryRow(ctx, `UPDATE message SET message_text = $1, updated_at = now()
		WHERE id = $2 RETURNING message_text`, "edited", messageID).Scan(&edited); err != nil {
		t.Fatalf("edit message as kvmm_app: %v", err)
	}
	if edited != "edited" {
		t.Fatalf("edited message = %q", edited)
	}
	for _, check := range []struct {
		name  string
		query string
		args  []any
	}{
		{"reply", checkReplyChatByUUIDQuery, []any{messageUID, chatUID}},
		{"repost", checkRepostAccessByUUIDQuery, []any{messageUID, profileID}},
	} {
		t.Run(check.name, func(t *testing.T) {
			var got int64
			if err := tx.QueryRow(ctx, check.query, check.args...).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != messageID {
				t.Fatalf("locked message %d, want %d", got, messageID)
			}
		})
	}
}
