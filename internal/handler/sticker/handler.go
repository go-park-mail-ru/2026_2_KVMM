package sticker

import (
	"errors"
	"github.com/gorilla/mux"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"
	"net/http"
)

type Handler struct {
	repo     *repository.StickerRepository
	sessions *sessionusecase.UseCase
}

func New(repo *repository.StickerRepository, sessions *sessionusecase.UseCase) *Handler {
	return &Handler{repo: repo, sessions: sessions}
}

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
	id, _, err := h.sessions.Read(helpers.SessionCookie(r))
	if err != nil {
		helpers.WriteError(w, 401, "unauthorized", "authentication required")
		return
	}
	packs, err := h.repo.Packs(r.Context(), id, false, r.URL.Query().Get("mine") == "1")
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
	id, err := h.sessions.Authorize(helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"))
	if err != nil {
		if errors.Is(err, sessionusecase.ErrInvalidCSRF) {
			helpers.WriteError(w, 403, "csrf_failed", "invalid CSRF token")
		} else {
			helpers.WriteError(w, 401, "unauthorized", "authentication required")
		}
		return
	}
	uid := mux.Vars(r)["uid"]
	if !helpers.IsUUID(uid) {
		helpers.WriteError(w, 400, "validation_error", "invalid pack uid")
		return
	}
	if r.Method == http.MethodPut {
		err = h.repo.Install(r.Context(), id, uid)
	} else {
		err = h.repo.Uninstall(r.Context(), id, uid)
	}
	if errors.Is(err, repository.ErrStickerNotFound) {
		helpers.WriteError(w, 404, "not_found", "sticker pack not found")
		return
	}
	if err != nil {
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
	id, _, err := h.sessions.Read(helpers.SessionCookie(r))
	if err != nil {
		helpers.WriteError(w, 401, "unauthorized", "authentication required")
		return
	}
	uid := mux.Vars(r)["uid"]
	if !helpers.IsUUID(uid) {
		helpers.WriteError(w, 400, "validation_error", "invalid pack uid")
		return
	}
	pack, err := h.repo.Pack(r.Context(), id, uid)
	if errors.Is(err, repository.ErrStickerNotFound) {
		helpers.WriteError(w, 404, "not_found", "sticker pack not found")
		return
	}
	if err != nil {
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
