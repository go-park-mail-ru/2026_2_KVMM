package chat

import (
	"kvmm/internal/domain"
	"net/http"

	"kvmm/internal/handler/helpers"
)

// List возвращает список чатов текущего пользователя с пагинацией
// List godoc
// @Summary Получить список чатов
// @Description Возвращает чаты, в которых состоит текущий пользователь
// @Tags chats
// @Security SessionCookie
// @Produce json
// @Param cursor query string false "UUID последнего чата предыдущей страницы"
// @Param limit query int false "Размер страницы (максимум 10)" default(10) maximum(10)
// @Success 200 {object} domain.ChatsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/chats/list [get]
func (h *ChatHandler) List(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := helpers.UUIDPagination(r, 10)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	response, err := h.useCase.ListByUID(domain.WithPrivacyViewer(r.Context(), domain.PrivacyViewer{Preview: r.URL.Query().Get("preview")}), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
