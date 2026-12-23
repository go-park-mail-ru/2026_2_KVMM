package relationship

import (
	"net/http"

	"kvmm/internal/handler/helpers"
)

// Requests возвращает входящие запросы на связи
// Requests godoc
// @Summary Получить входящие запросы на связи
// @Description Возвращает активные запросы на связи, отправленные текущему пользователю
// @Tags relationships
// @Security SessionCookie
// @Produce json
// @Param relationships_type query string false "Фильтр по виду связи" Enums(friendship,family) example(friendship)
// @Param cursor query string false "UUID последнего профиля предыдущей страницы"
// @Param limit query int false "Размер страницы (максимум 10)" default(10) maximum(10)
// @Success 200 {object} domain.RelationshipsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/relationships/requests [get]
func (h *FriendsHandler) Requests(w http.ResponseWriter, r *http.Request) {

	cursor, limit, err := helpers.UUIDPagination(r, 10)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	response, err := h.useCase.Requests(
		viewerContext(r),
		helpers.SessionCookie(r),
		r.URL.Query().Get("relationships_type"),
		cursor,
		limit,
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
