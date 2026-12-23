package onlineconf

import (
	"errors"
	"github.com/gorilla/mux"
	"io"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	onlineconfusecase "kvmm/internal/usecase/onlineconf"
	sessionusecase "kvmm/internal/usecase/session"
	stickerusecase "kvmm/internal/usecase/sticker"
	"net/http"
	"strconv"
)

func (h *Handler) SetStickers(actions *stickerusecase.Administration) { h.stickers = actions }

type stickerInputError string

func (e stickerInputError) Error() string { return string(e) }

func (h *Handler) writeStickerError(w http.ResponseWriter, err error) {
	var input stickerInputError
	switch {
	case errors.As(err, &input):
		helpers.WriteError(w, 400, "validation_error", input.Error())
	case errors.Is(err, stickerusecase.ErrUnavailable):
		helpers.WriteError(w, 503, "unavailable", "stickers unavailable")
	case errors.Is(err, stickerusecase.ErrInvalidUID):
		helpers.WriteError(w, 400, "validation_error", "invalid pack uid")
	case errors.Is(err, stickerusecase.ErrInvalidPack):
		helpers.WriteError(w, 400, "validation_error", "invalid name or sticker images")
	case errors.Is(err, stickerusecase.ErrNotFound):
		helpers.WriteError(w, 404, "not_found", "pack not found")
	case errors.Is(err, sessionusecase.ErrUnauthorized), errors.Is(err, sessionusecase.ErrInvalidCSRF), errors.Is(err, onlineconfusecase.ErrForbidden):
		h.writeError(w, err)
	default:
		helpers.WriteInternalError(w, "stickers", err)
	}
}

// StickerPacks возвращает стикерпаки для администрирования.
// @Summary Список стикерпаков
// @Tags onlineconf
// @Security SessionCookie
// @Success 200 {object} object
// @Router /api/onlineconf/admin/sticker-packs [get]
func (h *Handler) StickerPacks(w http.ResponseWriter, r *http.Request) {
	packs, err := h.stickers.List(r.Context(), helpers.SessionCookie(r))
	if err != nil {
		h.writeStickerError(w, err)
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
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	pack, err := h.stickers.Create(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), func() (string, [][]byte, int, error) {
		r.Body = http.MaxBytesReader(w, r.Body, 17<<20)
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			return "", nil, 0, stickerInputError("invalid or oversized files")
		}
		inputs := r.MultipartForm.File["stickers"]
		if len(inputs) < 3 || len(inputs) > 30 {
			return "", nil, 0, stickerInputError("3 to 30 stickers required")
		}
		cover, err := strconv.Atoi(r.FormValue("cover_index"))
		if err != nil {
			return "", nil, 0, stickerInputError("invalid cover")
		}
		files := make([][]byte, 0, len(inputs))
		for _, input := range inputs {
			f, err := input.Open()
			if err != nil {
				return "", nil, 0, stickerInputError("cannot read file")
			}
			data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
			_ = f.Close()
			if err != nil {
				return "", nil, 0, stickerInputError("cannot read file")
			}
			files = append(files, data)
		}
		return r.FormValue("name"), files, cover, nil
	})
	if err != nil {
		h.writeStickerError(w, err)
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
	uid := mux.Vars(r)["uid"]
	err := h.stickers.SetPublished(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), uid, func() (bool, error) {
		var req domain.SetStickerPackPublishedRequest
		if err := helpers.DecodeJSON(w, r, &req); err != nil || req.Published == nil {
			return false, stickerInputError("published is required")
		}
		return *req.Published, nil
	})
	if err != nil {
		h.writeStickerError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
