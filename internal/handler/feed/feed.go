package feed

import (
	"kvmm/internal/domain"
	"net/http"
	"strconv"

	"kvmm/internal/handler/helpers"
)

// List возвращает последовательность публикаций ленты
// List godoc
// @Summary Лента публикаций
// @Description Возвращает посты в обратном хронологическом порядке
// @Tags feed
// @Param cursor query string false "UUID последнего поста предыдущей страницы"
// @Param limit query int false "Размер страницы (максимум 10)" default(10) maximum(10)
// @Produce json
// @Success 200 {object} domain.FeedResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/feed [get]
func (h *FeedHandler) List(w http.ResponseWriter, r *http.Request) {
	viewer, _ := domain.PrivacyViewerFromContext(r.Context())
	// Never fall back to a public page when session resolution failed.
	if h.enabled != nil && viewer.ID == 0 && helpers.SessionCookie(r) != "" {
		helpers.WriteError(w, http.StatusServiceUnavailable, "viewer_unavailable", "Cannot resolve feed viewer")
		return
	}
	screen := h.enabled != nil && h.enabled(viewer.ID)
	if screen {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 || limit > 10 {
			limit = 10
		}
		page, err := h.presentation.PresentationPage(r.Context(), "approved", q.Get("cursor"), limit, viewer.ID)
		if err != nil {
			helpers.WriteInternalError(w, "presentation.feed", err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		if page.Session != "" {
			helpers.WriteJSON(w, 200, page)
			return
		}
	}
	if !screen && r.URL.Query().Get("presentation") == "1" {
		helpers.WriteError(w, 403, "presentation_disabled", "Presentation disabled")
		return
	}
	cursor, limit, err := helpers.UUIDPagination(r, 10)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "invalid_pagination", err.Error())
		return
	}
	response, err := h.useCase.ListByUID(r.Context(), cursor, limit, helpers.SessionCookie(r), r.URL.Query().Get("preview"))
	if err != nil {
		helpers.WriteInternalError(w, "feed.list", err)
		return
	}
	if screen {
		type feedPage domain.FeedResponse
		helpers.WriteJSON(w, http.StatusOK, struct {
			feedPage
			Session string `json:"session"`
		}{feedPage: feedPage(response)})
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}
