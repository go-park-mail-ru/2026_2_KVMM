package posts

import (
	"errors"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	postusecase "kvmm/internal/usecase/post"
	"net/http"
	"strconv"
)

// Comments возвращает страницу комментариев публикации.
// @Summary Получить комментарии публикации
// @Tags posts
// @Produce json
// @Param uid path string true "UUID публикации"
// @Param cursor query string false "Курсор предыдущей страницы"
// @Param limit query int false "Размер страницы (максимум 50)"
// @Success 200 {object} domain.CommentsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/posts/{uid}/comments [get]
func (h *PostHandler) Comments(w http.ResponseWriter, r *http.Request) {
	uid, ok := postUID(w, r)
	if !ok {
		return
	}
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 50 {
			helpers.WriteError(w, http.StatusBadRequest, "validation_error", "limit must be between 1 and 50")
			return
		}
		limit = n
	}
	result, err := h.useCase.Comments(r.Context(), uid, r.URL.Query().Get("cursor"), limit, helpers.SessionCookie(r), r.URL.Query().Get("preview"))
	if errors.Is(err, domain.ErrInvalidCommentCursor) {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, result)
}

// CreateComment создаёт комментарий текущего пользователя.
// @Summary Прокомментировать публикацию
// @Tags posts
// @Security SessionCookie
// @Accept json
// @Param uid path string true "UUID публикации"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CreateCommentRequest true "Текст комментария (до 256 символов)"
// @Success 201 "Комментарий создан"
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/posts/{uid}/comments [post]
func (h *PostHandler) CreateComment(w http.ResponseWriter, r *http.Request) {
	uid, ok := postUID(w, r)
	if !ok {
		return
	}
	var req domain.CreateCommentRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	err := h.useCase.CreateCommentWithAttachments(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid, req.Text, req.AttachmentUIDs)
	if errors.Is(err, postusecase.ErrInvalidComment) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}
