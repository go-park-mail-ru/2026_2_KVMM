package onlineconf

import (
	"context"
	"errors"
	"github.com/gorilla/mux"
	"io"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	stickerusecase "kvmm/internal/usecase/sticker"
	"net/http"
	"strconv"
)

func (h *Handler) SetStickers(admin *stickerusecase.Admin, repo *repository.StickerRepository) {
	h.stickerAdmin = admin
	h.stickerRepo = repo
}
func (h *Handler) stickerWrite(w http.ResponseWriter, r *http.Request) bool {
	auth, ok := h.useCase.(interface {
		AuthorizeStickerWrite(context.Context, string, string) error
	})
	if !ok {
		helpers.WriteError(w, 503, "unavailable", "stickers unavailable")
		return false
	}
	if err := auth.AuthorizeStickerWrite(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token")); err != nil {
		h.writeError(w, err)
		return false
	}
	return true
}

// StickerPacks возвращает стикерпаки для администрирования.
// @Summary Список стикерпаков
// @Tags onlineconf
// @Security SessionCookie
// @Success 200 {object} object
// @Router /api/onlineconf/admin/sticker-packs [get]
func (h *Handler) StickerPacks(w http.ResponseWriter, r *http.Request) {
	if err := h.useCase.CheckAccess(r.Context(), helpers.SessionCookie(r)); err != nil {
		h.writeError(w, err)
		return
	}
	if h.stickerRepo == nil {
		helpers.WriteError(w, 503, "unavailable", "stickers unavailable")
		return
	}
	packs, err := h.stickerRepo.Packs(r.Context(), 0, true, false)
	if err != nil {
		helpers.WriteInternalError(w, "stickers", err)
		return
	}
	helpers.WriteJSON(w, 200, map[string]any{"packs": packs})
}

// CreateStickerPack публикует загруженный администратором набор.
// @Summary Создать стикерпак
// @Tags onlineconf
// @Security SessionCookie
// @Accept multipart/form-data
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param name formData string true "Название"
// @Param cover_index formData int true "Номер обложки с нуля"
// @Param stickers formData file true "PNG или WebP"
// @Success 201 {object} domain.StickerPack
// @Failure 400 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Router /api/onlineconf/admin/sticker-packs [post]
func (h *Handler) CreateStickerPack(w http.ResponseWriter, r *http.Request) {
	if !h.stickerWrite(w, r) {
		return
	}
	if h.stickerAdmin == nil {
		helpers.WriteError(w, 503, "unavailable", "stickers unavailable")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 17<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		helpers.WriteError(w, 400, "validation_error", "invalid or oversized files")
		return
	}
	defer r.MultipartForm.RemoveAll()
	inputs := r.MultipartForm.File["stickers"]
	if len(inputs) < 3 || len(inputs) > 30 {
		helpers.WriteError(w, 400, "validation_error", "3 to 30 stickers required")
		return
	}
	cover, err := strconv.Atoi(r.FormValue("cover_index"))
	if err != nil {
		helpers.WriteError(w, 400, "validation_error", "invalid cover")
		return
	}
	files := make([][]byte, 0, len(inputs))
	for _, input := range inputs {
		f, err := input.Open()
		if err != nil {
			helpers.WriteError(w, 400, "validation_error", "cannot read file")
			return
		}
		data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
		f.Close()
		if err != nil {
			helpers.WriteError(w, 400, "validation_error", "cannot read file")
			return
		}
		files = append(files, data)
	}
	pack, err := h.stickerAdmin.Create(r.Context(), r.FormValue("name"), files, cover)
	if errors.Is(err, stickerusecase.ErrInvalidPack) {
		helpers.WriteError(w, 400, "validation_error", "invalid name or sticker images")
		return
	}
	if err != nil {
		helpers.WriteInternalError(w, "stickers", err)
		return
	}
	helpers.WriteJSON(w, 201, pack)
}

// SetStickerPackPublished скрывает или публикует существующий пак.
// @Summary Изменить видимость стикерпака
// @Tags onlineconf
// @Security SessionCookie
// @Param uid path string true "UUID пака"
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Accept json
// @Param request body domain.SetStickerPackPublishedRequest true "Новый статус"
// @Success 204
// @Router /api/onlineconf/admin/sticker-packs/{uid} [patch]
func (h *Handler) SetStickerPackPublished(w http.ResponseWriter, r *http.Request) {
	if !h.stickerWrite(w, r) {
		return
	}
	uid := mux.Vars(r)["uid"]
	if !helpers.IsUUID(uid) {
		helpers.WriteError(w, 400, "validation_error", "invalid pack uid")
		return
	}
	var req domain.SetStickerPackPublishedRequest
	if err := helpers.DecodeJSON(w, r, &req); err != nil || req.Published == nil {
		helpers.WriteError(w, 400, "validation_error", "published is required")
		return
	}
	if h.stickerRepo == nil {
		helpers.WriteError(w, 503, "unavailable", "stickers unavailable")
		return
	}
	err := h.stickerRepo.SetPublished(r.Context(), uid, *req.Published)
	if errors.Is(err, repository.ErrStickerNotFound) {
		helpers.WriteError(w, 404, "not_found", "pack not found")
		return
	}
	if err != nil {
		helpers.WriteInternalError(w, "stickers", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
