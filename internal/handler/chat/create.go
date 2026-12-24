package chat

import (
	"net/http"

	"go.uber.org/zap"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/logging"
)

// Create создаёт чат с указанным пользователем
// Create godoc
// @Summary Создать чат
// @Description Создаёт чат между текущим пользователем и указанным пользователем
// @Tags chats
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CreateChatRequest true "Пользователь для создания чата"
// @Success 201 {object} domain.Chat
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 409 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/chats/create [post]
func (h *ChatHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateChatRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if !helpers.IsUUID(req.ProfileUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "profile_uid must be a valid UUID")
		return
	}

	chat, err := h.useCase.CreateByUID(domain.WithPrivacyViewer(r.Context(), domain.PrivacyViewer{Preview: r.URL.Query().Get("preview")}), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	participants, err := h.useCase.ActiveParticipantIDs(r.Context(), chat.ID)
	if err != nil {
		logging.Logger().Warn("chat subscriptions update failed", zap.Error(err))
	} else {
		h.hub.subscribeParticipants(chat.ID, chat.UID, participants)
	}
	helpers.WriteJSON(w, http.StatusCreated, chat)
}
