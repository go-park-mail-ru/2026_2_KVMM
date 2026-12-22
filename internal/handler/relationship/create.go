package relationship

import (
	"net/http"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

// Create отправляет запрос на произвольную связь после проверки CSRF-токена
// Create godoc
// @Summary Отправить запрос на связь
// @Description Отправляет указанному пользователю запрос на связь выбранного вида
// @Tags relationships
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CreateRelationshipRequest true "Данные для создания связи"
// @Success 201 {object} domain.ProfileRelationship "Созданная связь"
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 409 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/relationships/create [post]
func (h *FriendsHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateRelationshipRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if !helpers.IsUUID(req.ProfileUIDSlave) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "profile_uid_slave must be a valid UUID")
		return
	}
	relationship, err := h.useCase.CreateByUID(
		viewerContext(r),
		helpers.SessionCookie(r),
		r.Header.Get("X-CSRF-Token"),
		req,
	)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, relationship)
}
