package posts

import (
	"net/http"
	"strings"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

// SuggestCommunityPost отправляет пост на рассмотрение администрации сообщества.
// @Summary Предложить пост сообществу
// @Tags community-posts
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.SuggestCommunityPostRequest true "Предложенный пост"
// @Success 201 {object} domain.Post
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/community-posts/suggestions [post]
func (h *PostHandler) SuggestCommunityPost(w http.ResponseWriter, r *http.Request) {
	var req domain.SuggestCommunityPostRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if !helpers.IsUUID(req.CommunityUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "community_uid must be a valid UUID")
		return
	}
	post, err := h.useCase.SuggestCommunityPost(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), req)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, post)
}

// ListSuggestedCommunityPosts возвращает ожидающие решения предложения администрации сообщества.
// @Summary Получить предложенные посты сообщества
// @Tags community-posts
// @Security SessionCookie
// @Produce json
// @Param community_uid query string true "UUID сообщества"
// @Param cursor query string false "UUID последнего поста"
// @Param limit query int false "Размер страницы" default(10) maximum(100)
// @Success 200 {object} domain.CommunityPostSuggestionsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Router /api/community-posts/suggestions [get]
func (h *PostHandler) ListSuggestedCommunityPosts(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	communityUID := strings.TrimSpace(query.Get("community_uid"))
	if !helpers.IsUUID(communityUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "community_uid must be a valid UUID")
		return
	}
	cursor, limit, err := helpers.UUIDPagination(r, 100)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	response, err := h.useCase.SuggestedCommunityPosts(r.Context(), helpers.SessionCookie(r), communityUID, cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}

// ApproveSuggestedCommunityPost одобряет предложенный пост.
// @Summary Одобрить предложенный пост
// @Tags community-posts
// @Security SessionCookie
// @Param community_uid query string true "UUID сообщества"
// @Param post_uid query string true "UUID предложенного поста"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 200 {object} domain.Post
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/community-posts/suggestions/approve [patch]
func (h *PostHandler) ApproveSuggestedCommunityPost(w http.ResponseWriter, r *http.Request) {
	communityUID, postUID := strings.TrimSpace(r.URL.Query().Get("community_uid")), strings.TrimSpace(r.URL.Query().Get("post_uid"))
	if !helpers.IsUUID(communityUID) || !helpers.IsUUID(postUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "community_uid and post_uid must be valid UUIDs")
		return
	}
	post, err := h.useCase.ApproveSuggestedCommunityPost(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), communityUID, postUID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, post)
}

// RejectSuggestedCommunityPost отклоняет предложенный пост и скрывает его.
// @Summary Отклонить предложенный пост
// @Tags community-posts
// @Security SessionCookie
// @Param community_uid query string true "UUID сообщества"
// @Param post_uid query string true "UUID предложенного поста"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 204 "Пост отклонён"
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/community-posts/suggestions/reject [delete]
func (h *PostHandler) RejectSuggestedCommunityPost(w http.ResponseWriter, r *http.Request) {
	communityUID, postUID := strings.TrimSpace(r.URL.Query().Get("community_uid")), strings.TrimSpace(r.URL.Query().Get("post_uid"))
	if !helpers.IsUUID(communityUID) || !helpers.IsUUID(postUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "community_uid and post_uid must be valid UUIDs")
		return
	}
	if err := h.useCase.RejectSuggestedCommunityPost(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), communityUID, postUID); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
