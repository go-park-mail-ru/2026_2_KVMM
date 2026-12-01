package profile

import (
	"errors"
	"net/http"

	"kvmm/internal/handler/helpers"
	profileusecase "kvmm/internal/usecase/profile"
)

const (
	defaultPopularProfilesLimit = 10
	maxPopularProfilesLimit     = 50
)

// Popular возвращает пользователей, отсортированных по числу дружеских связей и заявок.
// @Summary Получить популярных пользователей
// @Description Связи типа friendship со статусом accepted или request учитываются у обоих участников.
// @Tags profile
// @Produce json
// @Param cursor query string false "UUID последнего профиля предыдущей страницы"
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.PopularProfilesResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/profiles/popular [get]
func (h *ProfileHandler) Popular(w http.ResponseWriter, r *http.Request) {
	cursor, limit, err := popularProfilesPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	response, err := h.useCase.Popular(r.Context(), cursor, limit)
	if err != nil {
		if errors.Is(err, profileusecase.ErrPopularUnavailable) {
			helpers.WriteInternalError(w, "profile.popular", err)
			return
		}
		helpers.WriteInternalError(w, "profile.popular", err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}

// popularProfilesPagination читает и проверяет параметры постраничного вывода популярных профилей.
func popularProfilesPagination(r *http.Request) (string, int, error) {
	cursor, limit, err := helpers.UUIDPagination(r, maxPopularProfilesLimit)
	if err != nil {
		return "", 0, err
	}
	if r.URL.Query().Get("limit") == "" {
		limit = defaultPopularProfilesLimit
	}
	return cursor, limit, nil
}
