package attachment

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/gorilla/mux"

	"kvmm/internal/handler/helpers"
	attachmentusecase "kvmm/internal/usecase/attachment"
)

type Handler struct{ useCase *attachmentusecase.UseCase }

func New(useCase *attachmentusecase.UseCase) *Handler { return &Handler{useCase: useCase} }

// Upload загружает файл текущего пользователя.
// @Summary Загрузить вложение
// @Tags attachments
// @Security SessionCookie
// @Accept multipart/form-data
// @Produce json
// @Param X-CSRF-Token header string true "CSRF-токен"
// @Param file formData file true "Файл до 10 МиБ"
// @Success 201 {object} domain.Attachment
// @Failure 400 {object} domain.ErrorResponse
// @Failure 401 {object} domain.ErrorResponse
// @Failure 403 {object} domain.ErrorResponse
// @Router /api/attachments [post]
func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, attachmentusecase.MaxSize+(1<<20))
	defer func() {
		if r.MultipartForm != nil {
			_ = r.MultipartForm.RemoveAll()
		}
	}()
	result, err := h.useCase.Upload(r.Context(), helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"), func() (io.ReadCloser, string, error) {
		file, header, err := r.FormFile("file")
		if err != nil {
			return nil, "", err
		}
		return file, header.Filename, nil
	})
	switch {
	case errors.Is(err, attachmentusecase.ErrInvalidCSRF):
		helpers.WriteError(w, 403, "csrf_failed", "invalid CSRF token")
		return
	case errors.Is(err, attachmentusecase.ErrUnauthorized):
		helpers.WriteError(w, 401, "unauthorized", "authentication required")
		return
	case errors.Is(err, attachmentusecase.ErrInvalidFile):
		helpers.WriteError(w, 400, "invalid_file", "file is required and must be at most 10 MiB")
		return
	case errors.Is(err, attachmentusecase.ErrInvalidAttachment):
		helpers.WriteError(w, 400, "invalid_file", "file must be 1 byte to 10 MiB")
		return
	case err != nil:
		helpers.WriteInternalError(w, "attachments", err)
		return
	}
	helpers.WriteJSON(w, http.StatusCreated, result)
}

// Download выдаёт файл с проверкой доступа к содержимому.
// @Summary Скачать вложение
// @Tags attachments
// @Param uid path string true "UUID вложения"
// @Param preview query int false "1 — просмотр безопасных изображений и видео"
// @Success 200 {file} binary
// @Failure 404 {object} domain.ErrorResponse
// @Router /api/attachments/{uid} [get]
func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	uid := mux.Vars(r)["uid"]
	if !helpers.IsUUID(uid) {
		helpers.WriteError(w, 404, "not_found", "file not found")
		return
	}
	f, info, err := h.useCase.Download(r.Context(), helpers.SessionCookie(r), uid)
	if errors.Is(err, attachmentusecase.ErrNotFound) {
		helpers.WriteError(w, 404, "not_found", "file not found")
		return
	}
	if err != nil {
		helpers.WriteInternalError(w, "attachments", err)
		return
	}
	defer f.Close()
	serveFile(w, r, f, info.Name, info.Size)
}

// serveFile отдаёт файлы для скачивания и позволяет просматривать распознанные изображения и видео.
func serveFile(w http.ResponseWriter, r *http.Request, f attachmentusecase.Content, name string, size int64) {
	disposition := "attachment"
	contentType := "application/octet-stream"
	if r.URL.Query().Get("preview") == "1" {
		if detected := previewContentType(f); detected != "" {
			disposition = "inline"
			contentType = detected
		}
	}
	header := mime.FormatMediaType(disposition, map[string]string{"filename": name})
	if header == "" {
		header = "attachment"
	}
	w.Header().Set("Content-Disposition", header)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Length", fmt.Sprint(size))
	http.ServeContent(w, r, name, time.Time{}, f)
}

// previewContentType определяет безопасный тип изображения или видео по содержимому файла.
func previewContentType(f io.ReaderAt) string {
	var data [512]byte
	n, err := f.ReadAt(data[:], 0)
	if err != nil && err != io.EOF {
		return ""
	}
	raw := data[:n]
	detected := http.DetectContentType(raw)
	switch detected {
	case "image/jpeg", "image/png", "image/gif", "image/webp", "image/bmp", "video/mp4", "video/webm", "video/avi", "application/ogg":
		return detected
	}
	// Файлы ISO Base Media могут использовать марки, которые DetectContentType не распознаёт.
	if len(raw) >= 12 && string(raw[4:8]) == "ftyp" {
		switch string(raw[8:12]) {
		case "avif", "avis":
			return "image/avif"
		case "heic", "heix", "hevc", "hevx":
			return "image/heic"
		case "mif1", "msf1":
			return "image/heif"
		case "qt  ":
			return "video/quicktime"
		case "isom", "iso2", "mp41", "mp42", "avc1", "M4V ":
			return "video/mp4"
		}
	}
	return ""
}
