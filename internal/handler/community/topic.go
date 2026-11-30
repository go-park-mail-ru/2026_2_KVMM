package community

import (
	"net/http"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"

	"github.com/gorilla/mux"
)

// Topics возвращает публичный список тематик сообщества.
// @Summary Получить тематики сообщества
// @Tags communities
// @Produce json
// @Param uid path string true "UUID сообщества"
// @Success 200 {object} domain.CommunityTopicsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/topics [get]
func (h *Handler) Topics(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	response, err := h.useCase.Topics(r.Context(), uid)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}

// AddTopic добавляет тематику сообщества.
// @Summary Добавить тематику сообщества
// @Tags communities
// @Security SessionCookie
// @Accept json
// @Produce json
// @Param uid path string true "UUID сообщества"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CreateCommunityTopicRequest true "Новая тематика"
// @Success 201 {object} domain.CommunityTopic
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 409 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/topics [post]
func (h *Handler) AddTopic(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	var req domain.CreateCommunityTopicRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	topic, err := h.useCase.AddTopic(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid, req.Name)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, topic)
}

// DeleteTopic удаляет тематику сообщества.
// @Summary Удалить тематику сообщества
// @Tags communities
// @Security SessionCookie
// @Param uid path string true "UUID сообщества"
// @Param topic_uid path string true "UUID тематики"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 204 "Тематика удалена"
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/topics/{topic_uid} [delete]
func (h *Handler) DeleteTopic(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	topicUID := mux.Vars(r)["topic_uid"]
	if !helpers.IsUUID(topicUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "topic_uid must be a valid UUID")
		return
	}
	if err := h.useCase.DeleteTopic(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid, topicUID); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
