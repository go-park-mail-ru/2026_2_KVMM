package relationship

import (
	"net/http"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

// List возвращает список связей текущего пользователя по типу
// List godoc
// @Summary Получить список связей по типу
// @Description Возвращает связи текущего пользователя с фильтрацией по статусу и виду
// @Tags relationships
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string false "CSRF-токен, если требуется политикой приложения"
// @Param relationships_status query string false "Статус связи" Enums(request,accepted,canceled)
// @Param relationships_type query string false "Вид связи" Enums(friendship,family) example(friendship)
// @Param cursor query string false "UUID последнего профиля предыдущей страницы"
// @Param limit query int false "Размер страницы (максимум 10)" default(10) maximum(10)
// @Success 200 {object} domain.RelationshipsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/relationships/list [get]
func (h *FriendsHandler) List(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := helpers.UUIDPagination(r, 10)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	response, err := h.useCase.List(viewerContext(r), helpers.SessionCookie(r), domain.ListRelationshipsRequest{
		RelationshipsStatus: domain.RelationshipStatus(r.URL.Query().Get("relationships_status")),
		RelationshipsType:   r.URL.Query().Get("relationships_type"),
		Cursor:              cursor,
		Limit:               limit,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}

// TypesList возвращает виды активных связей текущего пользователя
// TypesList godoc
// @Summary Получить список связей по типам
// @Description Возвращает виды связей, в которых участвует пользователь
// @Tags relationships
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string false "CSRF-токен, если требуется политикой приложения"
// @Success 200 {object} domain.RelationshipTypes
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/relationships/typeslist [get]
func (h *FriendsHandler) TypesList(w http.ResponseWriter, r *http.Request) {
	response, err := h.useCase.Types(viewerContext(r), helpers.SessionCookie(r))
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
