package profile

import (
	"errors"
	"net/http"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	profileusecase "kvmm/internal/usecase/profile"

	"github.com/gorilla/mux"
)

// Interests возвращает публичный список интересов указанного пользователя.
// @Summary Получить интересы пользователя
// @Tags profile
// @Produce json
// @Param uid path string true "UUID пользователя"
// @Success 200 {object} domain.ProfileInterestsResponse
// @Failure 400 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/profiles/{uid}/interests [get]
func (h *ProfileHandler) Interests(w http.ResponseWriter, r *http.Request) {
	profileUID := mux.Vars(r)["uid"]
	if !helpers.IsUUID(profileUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "uid must be a valid UUID")
		return
	}
	response, err := h.useCase.Interests(r.Context(), profileUID, helpers.SessionCookie(r), r.URL.Query().Get("preview"))
	if err != nil {
		h.writeInterestError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusOK, response)
}

// AddInterest добавляет интерес текущему пользователю.
// @Summary Добавить интерес
// @Tags profile
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param request body domain.CreateInterestRequest true "Новый интерес"
// @Success 201 {object} domain.Interest
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 409 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/profile/interests [post]
func (h *ProfileHandler) AddInterest(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateInterestRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	interest, err := h.useCase.AddInterest(
		r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), req.Name,
	)
	if err != nil {
		h.writeInterestError(w, err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, interest)
}

// DeleteInterest удаляет свой интерес по его UUID.
// @Summary Удалить интерес
// @Tags profile
// @Security SessionCookie
// @Param uid path string true "UUID интереса"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 204 "Интерес удалён"
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Failure 404 {object} domain.ErrorResponse
// @Failure 500 {object} domain.ErrorResponse
// @Router /api/profile/interests/{uid} [delete]
func (h *ProfileHandler) DeleteInterest(w http.ResponseWriter, r *http.Request) {
	interestUID := mux.Vars(r)["uid"]
	if !helpers.IsUUID(interestUID) {
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", "uid must be a valid UUID")
		return
	}
	if err := h.useCase.DeleteInterest(
		r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), interestUID,
	); err != nil {
		h.writeInterestError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeInterestError преобразует ошибки интересов в HTTP-ответы API.
func (h *ProfileHandler) writeInterestError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, profileusecase.ErrUnauthorized):
		helpers.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication required")
	case errors.Is(err, profileusecase.ErrInvalidCSRF):
		helpers.WriteError(w, http.StatusForbidden, "csrf_failed", "valid X-CSRF-Token header is required")
	case errors.Is(err, profileusecase.ErrProfileNotFound):
		helpers.WriteError(w, http.StatusNotFound, "profile_not_found", "profile not found")
	case errors.Is(err, profileusecase.ErrInterestNotFound):
		helpers.WriteError(w, http.StatusNotFound, "interest_not_found", "interest not found")
	case errors.Is(err, profileusecase.ErrInvalidInterest):
		helpers.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, profileusecase.ErrInterestLimit):
		helpers.WriteError(w, http.StatusConflict, "interest_limit", "maximum 20 active interests are allowed")
	case errors.Is(err, profileusecase.ErrInterestConflict):
		helpers.WriteError(w, http.StatusConflict, "interest_exists", "interest already exists")
	default:
		helpers.WriteInternalError(w, "profile.interests", err)
	}
}
