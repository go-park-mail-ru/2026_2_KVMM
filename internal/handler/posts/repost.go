package posts

import (
	"net/http"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

// Repost создаёт у текущего пользователя пустой пост со ссылкой на исходную публикацию.
// @Summary Репостнуть публикацию
// @Tags posts
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.RepostPostRequest true "UUID исходной публикации"
// @Success 201 {object} domain.RepostPostResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 409 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/posts/repost [post]
func (h *PostHandler) Repost(w http.ResponseWriter, r *http.Request) {
	var req domain.RepostPostRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if !helpers.IsUUID(req.RepostFromUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "repost_from must be a valid UUID")
		return
	}
	response, err := h.useCase.Repost(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, response)
}

// RemoveRepost снимает репост текущего пользователя с указанной публикации.
// @Summary Удалить репост
// @Tags posts
// @Security SessionCookie
// @Produce json
// @Param repost_from query string true "UUID исходной публикации"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 200 {object} domain.RemoveRepostResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/posts/repost [delete]
func (h *PostHandler) RemoveRepost(w http.ResponseWriter, r *http.Request) {
	sourceUID := r.URL.Query().Get("repost_from")
	if !helpers.IsUUID(sourceUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "repost_from must be a valid UUID")
		return
	}
	response, err := h.useCase.RemoveRepost(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), sourceUID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
