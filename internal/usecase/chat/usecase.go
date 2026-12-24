package chat

import (
	"context"
	"strings"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/report"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrUnauthorized   = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF    = sessionusecase.ErrInvalidCSRF
	ErrChatNotFound   = domain.ErrChatNotFound
	ErrNotParticipant = domain.ErrNotChatParticipant
	ErrEmptyMessage   = domain.ErrEmptyMessage
	ErrMessageTooLong = domain.ErrMessageTooLong
)

type chatRepository interface {
	ActiveParticipantIDs(context.Context, int64) ([]int64, error)
	ReadChatByUID(context.Context, int64, string) (domain.Chat, error)
	Create(context.Context, int64, int64) (domain.Chat, error)
	CreateByUUID(context.Context, int64, string) (domain.Chat, error)
	ListChatsByUUID(context.Context, int64, string, int) (domain.ChatsResponse, error)
	ListSubscriptionChats(context.Context, int64, string, int) (domain.ChatsResponse, error)
	IsParticipantByUUID(context.Context, string, int64) error
	ListChats(context.Context, int64, int64, int) (domain.ChatsResponse, error)
	IsParticipant(context.Context, int64, int64) error
}

type messageRepository interface {
	Create(context.Context, domain.CreateMessageParams) (domain.Message, error)
	ListMessages(context.Context, int64, int64, int) (domain.MessagesResponse, error)
	ListMessagesByUUID(context.Context, string, string, int) (domain.MessagesResponse, error)
	CreateByUUID(context.Context, domain.CreateMessageByUUIDParams) (domain.Message, error)
}

// UseCase содержит бизнес-логику личных чатов и сообщений
type UseCase struct {
	chats    chatRepository
	messages messageRepository
	sessions *sessionusecase.UseCase
}

// New создаёт usecase чатов
func New(chats chatRepository, messages messageRepository, sessions *sessionusecase.UseCase) *UseCase {
	return &UseCase{chats: chats, messages: messages, sessions: sessions}
}

// Create создаёт личный чат с указанным пользователем
func (u *UseCase) Create(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.CreateChatRequest,
) (domain.Chat, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Chat{}, err
	}
	chat, err := u.chats.Create(chatViewerContext(ctx, userID), userID, req.ProfileID)
	if err != nil {
		report.Failure(ctx, "chat", "create chat", err)
	}
	return chat, err
}

// CreateByUID создаёт личный чат с пользователем, указанным внешним UUID
func (u *UseCase) CreateByUID(ctx context.Context, sessionToken, csrfToken string, req domain.CreateChatRequest) (domain.Chat, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Chat{}, err
	}
	chat, err := u.chats.CreateByUUID(chatViewerContext(ctx, userID), userID, req.ProfileUID)
	if err != nil {
		report.Failure(ctx, "chat", "create chat", err)
	}
	return chat, err
}

// List возвращает чаты текущего пользователя
func (u *UseCase) List(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	cursor int64,
	limit int,
) (domain.ChatsResponse, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ChatsResponse{}, err
	}
	response, err := u.chats.ListChats(chatViewerContext(ctx, userID), userID, cursor, limit)
	if err != nil {
		report.Failure(ctx, "chat", "list chats", err)
	}
	return response, err
}

// ActiveParticipantIDs возвращает активных участников существующего чата.
func (u *UseCase) ActiveParticipantIDs(ctx context.Context, chatID int64) ([]int64, error) {
	return u.chats.ActiveParticipantIDs(ctx, chatID)
}

// ReadByUID возвращает сведения о чате текущего участника.
func (u *UseCase) ReadByUID(ctx context.Context, sessionToken, csrfToken, uid string) (domain.Chat, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Chat{}, err
	}
	return u.chats.ReadChatByUID(chatViewerContext(ctx, userID), userID, uid)
}

// ListForSubscription возвращает все чаты участника для WebSocket.
func (u *UseCase) ListForSubscription(ctx context.Context, sessionToken, csrfToken, cursor string, limit int) (domain.ChatsResponse, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ChatsResponse{}, err
	}
	return u.chats.ListSubscriptionChats(ctx, userID, cursor, limit)
}

// ListByUID возвращает чаты с UUID/курсором
func (u *UseCase) ListByUID(ctx context.Context, sessionToken, csrfToken, cursorUID string, limit int) (domain.ChatsResponse, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.ChatsResponse{}, err
	}
	response, err := u.chats.ListChatsByUUID(chatViewerContext(ctx, userID), userID, cursorUID, limit)
	if err != nil {
		return domain.ChatsResponse{}, err
	}
	if stickers, ok := u.messages.(interface {
		AttachMessageStickers(context.Context, []domain.Message) error
	}); ok {
		messages := make([]domain.Message, 0, len(response.Chats))
		indexes := make([]int, 0, len(response.Chats))
		for i := range response.Chats {
			if response.Chats[i].LastMessage != nil {
				messages = append(messages, *response.Chats[i].LastMessage)
				indexes = append(indexes, i)
			}
		}
		if err := stickers.AttachMessageStickers(ctx, messages); err != nil {
			return domain.ChatsResponse{}, err
		}
		for i, index := range indexes {
			response.Chats[index].LastMessage.Sticker = messages[i].Sticker
		}
	}
	if files, ok := u.messages.(interface {
		AttachMessageAttachments(context.Context, []domain.Message, int64) error
	}); ok {
		messages := make([]domain.Message, 0, len(response.Chats))
		indexes := make([]int, 0, len(response.Chats))
		for i := range response.Chats {
			if response.Chats[i].LastMessage != nil {
				messages = append(messages, *response.Chats[i].LastMessage)
				indexes = append(indexes, i)
			}
		}
		if err := files.AttachMessageAttachments(ctx, messages, userID); err != nil {
			return domain.ChatsResponse{}, err
		}
		for i, index := range indexes {
			response.Chats[index].LastMessage.Attachments = messages[i].Attachments
		}
	}
	response.CursorUID = cursorUID
	if len(response.Chats) > 0 {
		response.NextCursorUID = response.Chats[len(response.Chats)-1].UID
	}
	return response, nil
}

// Messages возвращает сообщения чата и связанные родительские сообщения
func (u *UseCase) Messages(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	chatID int64,
	cursor int64,
	limit int,
) (domain.MessagesResponse, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.MessagesResponse{}, err
	}
	if err := u.chats.IsParticipant(ctx, chatID, userID); err != nil {
		report.Failure(ctx, "chat", "check chat participant", err)
		return domain.MessagesResponse{}, err
	}
	response, err := u.messages.ListMessages(ctx, chatID, cursor, limit)
	if err != nil {
		report.Failure(ctx, "chat", "list messages", err)
	}
	return response, err
}

// MessagesByUID возвращает сообщения чата с UUID/курсором
func (u *UseCase) MessagesByUID(ctx context.Context, sessionToken, csrfToken, chatUID, cursorUID string, limit int) (domain.MessagesResponse, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.MessagesResponse{}, err
	}
	if err := u.chats.IsParticipantByUUID(ctx, chatUID, userID); err != nil {
		return domain.MessagesResponse{}, err
	}
	response, err := u.messages.ListMessagesByUUID(ctx, chatUID, cursorUID, limit)
	if err != nil {
		return domain.MessagesResponse{}, err
	}
	if files, ok := u.messages.(interface {
		AttachMessageAttachments(context.Context, []domain.Message, int64) error
	}); ok {
		if err := files.AttachMessageAttachments(ctx, response.Messages, userID); err != nil {
			return domain.MessagesResponse{}, err
		}
		if err := files.AttachMessageAttachments(ctx, response.Parents, userID); err != nil {
			return domain.MessagesResponse{}, err
		}
	}
	if stickers, ok := u.messages.(interface {
		AttachMessageStickers(context.Context, []domain.Message) error
	}); ok {
		if err := stickers.AttachMessageStickers(ctx, response.Messages); err != nil {
			return domain.MessagesResponse{}, err
		}
		if err := stickers.AttachMessageStickers(ctx, response.Parents); err != nil {
			return domain.MessagesResponse{}, err
		}
	}
	return response, nil
}

// Send отправляет сообщение в чат
func (u *UseCase) Send(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.SendMessageRequest,
) (domain.Message, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Message{}, err
	}
	if req.MessageText == nil || strings.TrimSpace(*req.MessageText) == "" {
		return domain.Message{}, domain.ErrEmptyMessage
	}
	if len([]rune(*req.MessageText)) > 256 {
		return domain.Message{}, domain.ErrMessageTooLong
	}
	message, err := u.messages.Create(ctx, domain.CreateMessageParams{
		ChatID:      req.ChatID,
		AuthorID:    userID,
		MessageText: req.MessageText,
		RepostFrom:  req.RepostFrom,
		ReplyFrom:   req.ReplyFrom,
	})
	if err != nil {
		report.Failure(ctx, "chat", "send message", err)
	}
	return message, err
}

// SendByUID отправляет сообщение, используя внешние UUID чата и сообщений.
func (u *UseCase) SendByUID(ctx context.Context, sessionToken, csrfToken string, req domain.SendMessageRequest) (domain.Message, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Message{}, err
	}
	if (req.MessageText == nil || strings.TrimSpace(*req.MessageText) == "") && len(req.AttachmentUIDs) == 0 && req.StickerUID == "" {
		return domain.Message{}, domain.ErrEmptyMessage
	}
	if req.MessageText != nil && len([]rune(*req.MessageText)) > 256 {
		return domain.Message{}, domain.ErrMessageTooLong
	}
	if req.MessageText == nil {
		empty := ""
		req.MessageText = &empty
	}
	params := domain.CreateMessageByUUIDParams{ChatUID: req.ChatUID, AuthorID: userID, MessageText: req.MessageText, AttachmentUIDs: req.AttachmentUIDs, StickerUID: req.StickerUID}
	if req.RepostFromUID != nil {
		params.RepostFromUID = *req.RepostFromUID
	}
	if req.ReplyFromUID != nil {
		params.ReplyFromUID = *req.ReplyFromUID
	}
	message, err := u.messages.CreateByUUID(ctx, params)
	if err != nil {
		report.Failure(ctx, "chat", "send message", err)
	}
	return message, err
}

func chatViewerContext(ctx context.Context, id int64) context.Context {
	viewer, ok := domain.PrivacyViewerFromContext(ctx)
	if !ok {
		return ctx
	}
	viewer.ID = id
	return domain.WithPrivacyViewer(ctx, viewer)
}
