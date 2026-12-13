package repository

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
	"os"
	"testing"
)

func TestStickerPacksAndMessagesIntegration(t *testing.T) {
	url := os.Getenv("POSTGRES_TEST_URL")
	if url == "" {
		t.Skip("requires an isolated test database")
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
	var profile, outsider int64
	for _, p := range []*int64{&profile, &outsider} {
		if err = tx.QueryRow(ctx, `INSERT INTO profile(nickname,password_hash) VALUES ('stick_' || substring(gen_random_uuid()::text,1,20),'test') RETURNING id`).Scan(p); err != nil {
			t.Fatal(err)
		}
	}
	repo := NewStickerRepository(tx)
	pack, err := repo.CreatePack(ctx, "Котики", []string{"/one.png", "/two.png", "/three.png"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	if pack.CoverURL != "/two.png" || len(pack.Stickers) != 3 {
		t.Fatalf("created: %+v", pack)
	}
	for i := 0; i < 2; i++ {
		if err = repo.Install(ctx, profile, pack.UID); err != nil {
			t.Fatal(err)
		}
	}
	packs, err := repo.Packs(ctx, profile, false, true)
	if err != nil || len(packs) != 1 || packs[0].CoverURL != "/two.png" || len(packs[0].Stickers) != 3 {
		t.Fatalf("installed: %+v %v", packs, err)
	}
	detail, err := repo.Pack(ctx, profile, pack.UID)
	if err != nil || !detail.Installed || len(detail.Stickers) != 3 {
		t.Fatalf("detail: %+v %v", detail, err)
	}
	var chatID int64
	var chatUID string
	if err = tx.QueryRow(ctx, `INSERT INTO chat DEFAULT VALUES RETURNING id,uid::text`).Scan(&chatID, &chatUID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO chat_profile(chat_id,profile_id) VALUES($1,$2)`, chatID, profile); err != nil {
		t.Fatal(err)
	}
	msgRepo := NewMessageRepository(tx)
	empty := ""
	message, err := msgRepo.CreateByUUID(ctx, CreateMessageByUUIDParams{ChatUID: chatUID, AuthorID: profile, MessageText: &empty, StickerUID: pack.Stickers[0].UID})
	if err != nil || message.Sticker == nil {
		t.Fatalf("send: %+v %v", message, err)
	}
	if _, err = msgRepo.CreateByUUID(ctx, CreateMessageByUUIDParams{ChatUID: chatUID, AuthorID: outsider, MessageText: &empty, StickerUID: pack.Stickers[0].UID}); !errors.Is(err, ErrNotChatParticipant) {
		t.Fatalf("outsider: %v", err)
	}
	chats, err := NewChatRepository(tx).ListChatsByUUID(ctx, profile, "", 10)
	if err != nil || len(chats.Chats) != 1 || chats.Chats[0].LastMessage == nil {
		t.Fatalf("chat list: %+v %v", chats, err)
	}
	last := []domain.Message{*chats.Chats[0].LastMessage}
	if err = msgRepo.AttachMessageStickers(ctx, last); err != nil || last[0].Sticker == nil {
		t.Fatalf("last sticker: %+v %v", last, err)
	}
	if err = repo.SetPublished(ctx, pack.UID, false); err != nil {
		t.Fatal(err)
	}
	if _, err = repo.Pack(ctx, profile, pack.UID); !errors.Is(err, ErrStickerNotFound) {
		t.Fatalf("hidden detail: %v", err)
	}
	if err = repo.Install(ctx, outsider, pack.UID); !errors.Is(err, ErrStickerNotFound) {
		t.Fatalf("hidden installed: %v", err)
	}
	if _, err = msgRepo.CreateByUUID(ctx, CreateMessageByUUIDParams{ChatUID: chatUID, AuthorID: profile, MessageText: &empty, StickerUID: pack.Stickers[0].UID}); !errors.Is(err, ErrStickerNotFound) {
		t.Fatalf("hidden sent: %v", err)
	}
	messages := []domain.Message{message}
	messages[0].Sticker = nil
	if err = msgRepo.AttachMessageStickers(ctx, messages); err != nil || messages[0].Sticker == nil || messages[0].Sticker.UID != pack.Stickers[0].UID {
		t.Fatalf("history: %+v %v", messages, err)
	}
	if err = repo.Uninstall(ctx, profile, pack.UID); err != nil {
		t.Fatal(err)
	}
}
