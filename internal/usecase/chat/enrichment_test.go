package chat

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"
	"kvmm/internal/domain"
	chatmock "kvmm/internal/mocks/chat"
	sessionmock "kvmm/internal/mocks/session"
	sessionusecase "kvmm/internal/usecase/session"
)

type enrichedMessages struct {
	*chatmock.MockmessageRepository
	stickerErr, fileErr error
}

func (m *enrichedMessages) AttachMessageStickers(_ context.Context, messages []domain.Message) error {
	if m.stickerErr != nil {
		return m.stickerErr
	}
	for i := range messages {
		messages[i].Sticker = &domain.Sticker{UID: "sticker"}
	}
	return nil
}
func (m *enrichedMessages) AttachMessageAttachments(_ context.Context, messages []domain.Message, _ int64) error {
	if m.fileErr != nil {
		return m.fileErr
	}
	for i := range messages {
		messages[i].Attachments = []domain.Attachment{{UID: "file"}}
	}
	return nil
}
func TestChatMessageEnrichment(t *testing.T) {
	ctrl := gomock.NewController(t)
	ctx := context.Background()
	chats := chatmock.NewMockchatRepository(ctrl)
	messages := &enrichedMessages{MockmessageRepository: chatmock.NewMockmessageRepository(ctrl)}
	sessions := sessionmock.NewMockSessionReader(ctrl)
	u := New(chats, messages, sessionusecase.New(sessions))
	sessions.EXPECT().Read("s").Return(int64(7), "csrf", nil).AnyTimes()
	sessions.EXPECT().ValidateCSRF("s", "csrf").Return(nil).AnyTimes()
	chats.EXPECT().ListChatsByUUID(ctx, int64(7), "cursor", 10).Return(domain.ChatsResponse{Chats: []domain.Chat{{UID: "chat", LastMessage: &domain.Message{ID: 1}}, {UID: "empty"}}}, nil)
	got, err := u.ListByUID(ctx, "s", "csrf", "cursor", 10)
	if err != nil || got.CursorUID != "cursor" || got.NextCursorUID != "empty" || got.Chats[0].LastMessage.Sticker == nil || len(got.Chats[0].LastMessage.Attachments) != 1 {
		t.Fatalf("chats=%+v err=%v", got, err)
	}
	for _, failure := range []string{"stickers", "files"} {
		messages.stickerErr = nil
		messages.fileErr = nil
		if failure == "stickers" {
			messages.stickerErr = errors.New("stickers")
		} else {
			messages.fileErr = errors.New("files")
		}
		chats.EXPECT().ListChatsByUUID(ctx, int64(7), "", 10).Return(domain.ChatsResponse{Chats: []domain.Chat{{LastMessage: &domain.Message{}}}}, nil)
		if _, err = u.ListByUID(ctx, "s", "csrf", "", 10); err == nil {
			t.Fatalf("%s error ignored", failure)
		}
	}
	messages.stickerErr = nil
	messages.fileErr = nil
	chats.EXPECT().IsParticipantByUUID(ctx, "chat", int64(7)).Return(nil)
	messages.EXPECT().ListMessagesByUUID(ctx, "chat", "", 10).Return(domain.MessagesResponse{Messages: []domain.Message{{ID: 1}}, Parents: []domain.Message{{ID: 2}}}, nil)
	response, err := u.MessagesByUID(ctx, "s", "csrf", "chat", "", 10)
	if err != nil || response.Messages[0].Sticker == nil || response.Parents[0].Sticker == nil || len(response.Parents[0].Attachments) != 1 {
		t.Fatalf("messages=%+v err=%v", response, err)
	}
	for _, failure := range []string{"files", "stickers"} {
		messages.fileErr = nil
		messages.stickerErr = nil
		if failure == "files" {
			messages.fileErr = errors.New("files")
		} else {
			messages.stickerErr = errors.New("stickers")
		}
		chats.EXPECT().IsParticipantByUUID(ctx, "chat", int64(7)).Return(nil)
		messages.EXPECT().ListMessagesByUUID(ctx, "chat", "", 10).Return(domain.MessagesResponse{}, nil)
		if _, err = u.MessagesByUID(ctx, "s", "csrf", "chat", "", 10); err == nil {
			t.Fatalf("%s error ignored", failure)
		}
	}
}
