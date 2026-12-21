package chat

import (
	"errors"
	"net/http"

	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	chusecase "kvmm/internal/usecase/chat"
	sessionusecase "kvmm/internal/usecase/session"
)

// ChatHandler обрабатывает запросы к чатам и сообщениям
type ChatHandler struct {
	useCase       *chusecase.UseCase
	sessions      *sessionusecase.UseCase
	hub           *chatHub
	allowedOrigin string
}

// NewChatHandler создаёт обработчик чатов
func NewChatHandler(useCase *chusecase.UseCase, sessions *sessionusecase.UseCase, origins ...string) *ChatHandler {
	allowedOrigin := "http://localhost:8001"
	if len(origins) > 0 && origins[0] != "" {
		allowedOrigin = origins[0]
	}
	return &ChatHandler{useCase: useCase, sessions: sessions, hub: newChatHub(), allowedOrigin: allowedOrigin}
}

func (h *ChatHandler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, repository.ErrPrivate):
		helpers.WriteError(w, 403, "privacy_denied", "Действие ограничено настройками приватности")
	case errors.Is(err, chusecase.ErrUnauthorized):
		helpers.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	case errors.Is(err, chusecase.ErrInvalidCSRF):
		helpers.WriteError(w, http.StatusForbidden, "csrf_failed", "valid X-CSRF-Token header is required")
	case errors.Is(err, repository.ErrInvalidAttachment):
		helpers.WriteError(w, http.StatusBadRequest, "invalid_attachment", "invalid or already used attachment")
	case errors.Is(err, repository.ErrStickerNotFound):
		helpers.WriteError(w, http.StatusNotFound, "sticker_not_found", "sticker not found")
	case errors.Is(err, chusecase.ErrChatNotFound):
		helpers.WriteError(w, http.StatusNotFound, "chat_not_found", "chat not found")
	case errors.Is(err, chusecase.ErrNotParticipant):
		helpers.WriteError(w, http.StatusForbidden, "not_chat_participant", "user is not a chat participant")
	default:
		helpers.WriteInternalError(w, "chat", err)
	}
}
