package sticker

import (
	"errors"
	"github.com/gorilla/mux"
	"kvmm/internal/handler/helpers"
	stickerusecase "kvmm/internal/usecase/sticker"
	"net/http"
)

type Handler struct{ useCase *stickerusecase.User }

func New(useCase *stickerusecase.User) *Handler { return &Handler{useCase: useCase} }

// List возвращает опубликованные стикерпаки.
// @Summary Каталог стикерпаков
// @Tags stickers
// @Security SessionCookie
// @Produce json
// @Param mine query int false "1 — только установленные паки"
// @Success 200 {object} object
// @Failure 401 {object} domain.ErrorResponse
// @Router /api/sticker-packs [get]
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	packs, err := h.useCase.List(r.Context(), helpers.SessionCookie(r), r.URL.Query().Get("mine") == "1")
	if errors.Is(err, stickerusecase.ErrUnauthorized) {
		helpers.WriteError(w, 401, "unauthorized", "authentication required")
		return
	}
	if err != nil {
		helpers.WriteInternalError(w, "stickers", err)
		return
	}
	helpers.WriteJSON(w, 200, map[string]any{"packs": packs})
}

// Change добавляет или удаляет пак из списка текущего пользователя.
// @Summary Установить стикерпак
// @Tags stickers
// @Security SessionCookie
// @Param uid path string true "UUID пака"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Success 204
// @Router /api/sticker-packs/{uid}/install [put]
// @Router /api/sticker-packs/{uid}/install [delete]
func (h *Handler) Change(w http.ResponseWriter, r *http.Request) {
	uid := mux.Vars(r)["uid"]
	err := h.useCase.Change(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid, r.Method == http.MethodPut)
	switch {
	case errors.Is(err, stickerusecase.ErrInvalidCSRF):
		helpers.WriteError(w, 403, "csrf_failed", "invalid CSRF token")
		return
	case errors.Is(err, stickerusecase.ErrUnauthorized):
		helpers.WriteError(w, 401, "unauthorized", "authentication required")
		return
	case errors.Is(err, stickerusecase.ErrInvalidUID):
		helpers.WriteError(w, 400, "validation_error", "invalid pack uid")
		return
	case errors.Is(err, stickerusecase.ErrNotFound):
		helpers.WriteError(w, 404, "not_found", "sticker pack not found")
		return
	case err != nil:
		helpers.WriteInternalError(w, "stickers", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Detail возвращает опубликованный пак со стикерами.
// @Summary Получить стикерпак
// @Tags stickers
// @Security SessionCookie
// @Param uid path string true "UUID пака"
// @Success 200 {object} domain.StickerPack
// @Router /api/sticker-packs/{uid} [get]
func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	uid := mux.Vars(r)["uid"]
	pack, err := h.useCase.Detail(r.Context(), helpers.SessionCookie(r), uid)
	switch {
	case errors.Is(err, stickerusecase.ErrUnauthorized):
		helpers.WriteError(w, 401, "unauthorized", "authentication required")
		return
	case errors.Is(err, stickerusecase.ErrInvalidUID):
		helpers.WriteError(w, 400, "validation_error", "invalid pack uid")
		return
	case errors.Is(err, stickerusecase.ErrNotFound):
		helpers.WriteError(w, 404, "not_found", "sticker pack not found")
		return
	case err != nil:
		helpers.WriteInternalError(w, "stickers", err)
		return
	}
	helpers.WriteJSON(w, 200, pack)
}

// Mine возвращает установленные паки текущего пользователя.
// @Summary Получить свои стикерпаки
// @Tags stickers
// @Security SessionCookie
// @Success 200 {object} object
// @Router /api/sticker-packs/mine [get]
func (h *Handler) Mine(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	q.Set("mine", "1")
	r.URL.RawQuery = q.Encode()
	h.List(w, r)
}
