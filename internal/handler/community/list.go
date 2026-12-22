package community

import (
	"net/http"

	"kvmm/internal/handler/helpers"

	"github.com/gorilla/mux"
)

// List возвращает публичный список сообществ
// @Summary Получить список сообществ
// @Tags communities
// @Produce json
// @Param cursor query string false "UUID последнего элемента предыдущей страницы"
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.CommunityPage
// @Router /api/communities [get]
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	page, err := h.useCase.List(r.Context(), cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

// Popular возвращает сообщества, отсортированные по количеству активных подписчиков.
// @Summary Получить популярные сообщества
// @Tags communities
// @Produce json
// @Param cursor query string false "UUID последнего элемента предыдущей страницы"
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.CommunityPage
// @Failure 400 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/communities/popular [get]
func (h *Handler) Popular(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	page, err := h.useCase.Popular(r.Context(), cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

// Subscriptions возвращает подписки текущего пользователя
// @Summary Получить список подписок
// @Tags communities
// @Security SessionCookie
// @Produce json
// @Param cursor query string false "UUID последнего элемента предыдущей страницы"
// @Param limit query int false "limit" default(10) maximum(50)
// @Success 200 {object} domain.CommunityPage
// @Failure 401 {object} domain.ErrorResponse
// @Router /api/communities/subscriptions [get]
func (h *Handler) Subscriptions(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	page, err := h.useCase.Subscriptions(r.Context(), helpers.SessionCookie(r), cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

// ProfileSubscriptions возвращает публичный список сообществ, на которые подписан указанный пользователь.
// @Summary Получить подписки пользователя
// @Tags communities
// @Produce json
// @Param profile_uid path string true "UUID профиля"
// @Param cursor query string false "UUID последнего элемента предыдущей страницы"
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.CommunityPage
// @Failure 400 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/communities/subscriptions/{profile_uid} [get]
func (h *Handler) ProfileSubscriptions(w http.ResponseWriter, r *http.Request) {
	profileUID := mux.Vars(r)["profile_uid"]
	if !helpers.IsUUID(profileUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "profile_uid must be a valid UUID")
		return
	}
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	page, err := h.useCase.ProfileSubscriptions(r.Context(), profileUID, cursor, limit, helpers.SessionCookie(r), r.URL.Query().Get("preview"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

// Subscribers возвращает публичный список подписчиков сообщества.
// @Summary Получить подписчиков сообщества
// @Tags communities
// @Produce json
// @Param uid path string true "UUID сообщества"
// @Param cursor query string false "UUID последнего элемента предыдущей страницы"
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.CommunitySubscribersResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/subscribers [get]
func (h *Handler) Subscribers(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	response, err := h.useCase.Subscribers(r.Context(), uid, cursor, limit, helpers.SessionCookie(r), r.URL.Query().Get("preview"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
