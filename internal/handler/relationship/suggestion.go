package relationship

import (
	"net/http"

	"kvmm/internal/handler/helpers"
)

// Suggestions возвращает список профилей, которым текущий пользователь может имень связь
// Suggestions godoc
// @Summary Получить список профилей возможных связей получателя по типу
// @Description Возвращает список профилей, которым текущий пользователь может имень связь.
// @Tags relationships
// @Security SessionCookie
// @Produce json
// @Success 200 {object} domain.RelationshipSuggestionsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/relationships/suggestions [get]
func (h *FriendsHandler) Suggestions(w http.ResponseWriter, r *http.Request) {
	response, err := h.useCase.Suggestions(viewerContext(r), helpers.SessionCookie(r))
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
