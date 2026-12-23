package community

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
)

// Subscribe оформляет подписку текущего пользователя
// @Summary Подписаться на сообщество
// @Tags communities
// @Security SessionCookie
// @Param uid path string true "UUID сообщества"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 204 "Подписка оформлена"
// @Failure 401 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/subscribe [post]
func (h *Handler) Subscribe(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	if err := h.useCase.Subscribe(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Unsubscribe отменяет подписку текущего пользователя
// @Summary Отписаться от сообщества
// @Tags communities
// @Security SessionCookie
// @Param uid path string true "UUID сообщества"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 204 "Подписка отменена"
// @Failure 401 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/subscribe [delete]
func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	if err := h.useCase.Unsubscribe(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// AssignAdmin назначает администратора сообщества либо снимает эту роль.
// Выполнить операцию может только владелец сообщества.
// @Summary Назначить или снять администратора
// @Tags communities
// @Security SessionCookie
// @Accept json
// @Param uid path string true "UUID сообщества"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.AssignCommunityAdminRequest true "UUID участника"
// @Success 204 "Роль администратора изменена"
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/admins [post]
// @Router /api/communities/{uid}/admins [delete]
func (h *Handler) AssignAdmin(w http.ResponseWriter, r *http.Request) {
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	var req domain.AssignCommunityAdminRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if !helpers.IsUUID(req.ProfileUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "profile_uid must be a valid UUID")
		return
	}
	if err := h.useCase.AssignAdmin(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid, req.ProfileUID, r.Method == http.MethodPost); err != nil {
		h.writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListAdmins возвращает назначенных администраторов. Доступно только владельцу.
// @Summary Получить администраторов сообщества
// @Tags communities
// @Security SessionCookie
// @Produce json
// @Param uid path string true "UUID сообщества"
// @Param cursor query string false "UUID последнего администратора предыдущей страницы"
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.CommunityAdminsPage
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Router /api/communities/{uid}/admins [get]
func (h *Handler) ListAdmins(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	page, err := h.useCase.ListAdmins(domain.WithPrivacyViewer(r.Context(), domain.PrivacyViewer{Preview: r.URL.Query().Get("preview")}), helpers.SessionCookie(r), uid, cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	uid, ok := communityUID(w, r)
	if !ok {
		return
	}
	cursor, limit, err := communityPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(query) > 128 {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "q must have at most 128 characters")
		return
	}
	page, err := h.useCase.ListMembers(domain.WithPrivacyViewer(r.Context(), domain.PrivacyViewer{Preview: r.URL.Query().Get("preview")}), helpers.SessionCookie(r), uid, query, cursor, limit)
	if err != nil {
		h.writeError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, page)
}
