package posts

import (
	"errors"
	"net/http"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	postusecase "kvmm/internal/usecase/post"
)

// Create создаёт публикацию от имени текущего пользователя
// Create godoc
// @Summary Создать публикацию
// @Description Создаёт публикацию текущего пользователя. Автор определяется по сессии
// @Tags posts
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CreatePostRequest true "Данные публикации"
// @Success 201 {object} domain.Post
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/posts/create [post]
func (h *PostHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req domain.CreatePostRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	post, err := h.useCase.Create(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, post)
}

// CreateCommunity создаёт публикацию от имени сообщества.
// @Summary Создать публикацию сообщества
// @Tags community-posts
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CommunityPostRequest true "Публикация сообщества"
// @Success 201 {object} domain.Post
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/community-posts/create [post]
func (h *PostHandler) CreateCommunity(w http.ResponseWriter, r *http.Request) {
	var req domain.CommunityPostRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if !helpers.IsUUID(req.CommunityUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "community_uid must be a valid UUID")
		return
	}
	post, err := h.useCase.CreateCommunityPost(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, post)
}

func (h *PostHandler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, postusecase.ErrUnauthorized):
		helpers.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	case errors.Is(err, postusecase.ErrInvalidCSRF):
		helpers.WriteError(w, http.StatusForbidden, "csrf_failed", "valid X-CSRF-Token header is required")
	case errors.Is(err, repository.ErrPrivate):
		helpers.WriteError(w, 403, "private", "Действие недоступно")
	case errors.Is(err, postusecase.ErrForbidden):
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "you can change only your own post")
	case errors.Is(err, postusecase.ErrTextTooLong):
		helpers.WriteError(w, http.StatusBadRequest, "post_text_too_long", err.Error())
	case errors.Is(err, postusecase.ErrFeatureDisabled):
		helpers.WriteError(w, http.StatusForbidden, "feature_disabled", err.Error())
	case errors.Is(err, repository.ErrInvalidAttachment):
		helpers.WriteError(w, http.StatusBadRequest, "invalid_attachment", "invalid or already used attachment")
	case errors.Is(err, postusecase.ErrInvalidPost):
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, postusecase.ErrPostNotFound), errors.Is(err, postusecase.ErrProfileNotFound):
		helpers.WriteError(w, http.StatusNotFound, "not_found", "post or profile not found")
	case errors.Is(err, postusecase.ErrRepostNotFound):
		helpers.WriteError(w, http.StatusNotFound, "repost_not_found", "active repost not found")
	case errors.Is(err, postusecase.ErrPostAlreadyReposted):
		helpers.WriteError(w, http.StatusConflict, "already_reposted", "remove the existing repost before creating a new one")
	case errors.Is(err, postusecase.ErrCommunityNotFound):
		helpers.WriteError(w, http.StatusNotFound, "not_found", "community or post not found")
	case errors.Is(err, postusecase.ErrCommunityForbidden):
		helpers.WriteError(w, http.StatusForbidden, "forbidden", "community post permission denied")
	default:
		helpers.WriteInternalError(w, "posts", err)
	}
}
