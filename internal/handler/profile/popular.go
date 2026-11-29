package profile

import (
	"errors"
	"net/http"
	"strconv"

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
// @Param offset query int false "Смещение" default(0)
// @Param limit query int false "Размер страницы" default(10) maximum(50)
// @Success 200 {object} domain.PopularProfilesResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/profiles/popular [get]
func (h *ProfileHandler) Popular(w http.ResponseWriter, r *http.Request) {
	offset, limit, err := popularProfilesPagination(r)
	if err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	response, err := h.useCase.Popular(r.Context(), offset, limit)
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
func popularProfilesPagination(r *http.Request) (int, int, error) {
	offset, limit := 0, defaultPopularProfilesLimit
	var err error
	if rawOffset := r.URL.Query().Get("offset"); rawOffset != "" {
		offset, err = strconv.Atoi(rawOffset)
		if err != nil || offset < 0 {
			return 0, 0, errors.New("offset must be a non-negative integer")
		}
	}
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		limit, err = strconv.Atoi(rawLimit)
		if err != nil || limit < 1 || limit > maxPopularProfilesLimit {
			return 0, 0, errors.New("limit must be between 1 and 50")
		}
	}
	return offset, limit, nil
}
