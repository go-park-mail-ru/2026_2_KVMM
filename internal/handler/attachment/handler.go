package attachment

import (
	"errors"
	"fmt"
	"github.com/gorilla/mux"
	"io"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"
	"mime"
	"net/http"
	"os"
	"time"
)

type Handler struct {
	repo     *repository.AttachmentRepository
	sessions *sessionusecase.UseCase
}

func New(repo *repository.AttachmentRepository, sessions *sessionusecase.UseCase) *Handler {
	return &Handler{repo: repo, sessions: sessions}
}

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
	user, err := h.sessions.Authorize(helpers.SessionCookie(r), r.Header.Get("X-CSRF-Token"))
	if err != nil {
		if errors.Is(err, sessionusecase.ErrInvalidCSRF) {
			helpers.WriteError(w, 403, "csrf_failed", "invalid CSRF token")
		} else {
			helpers.WriteError(w, 401, "unauthorized", "authentication required")
		}
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, repository.MaxAttachmentSize+(1<<20))
	file, header, err := r.FormFile("file")
	if err != nil {
		helpers.WriteError(w, 400, "invalid_file", "file is required and must be at most 10 MiB")
		return
	}
	defer file.Close()
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	result, err := h.repo.Create(r.Context(), user, header.Filename, file)
	if errors.Is(err, repository.ErrInvalidAttachment) {
		helpers.WriteError(w, 400, "invalid_file", "file must be 1 byte to 10 MiB")
		return
	}
	if err != nil {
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
	var viewer int64
	if token := helpers.SessionCookie(r); token != "" {
		viewer, _, _ = h.sessions.Read(token)
	}
	f, info, err := h.repo.Open(r.Context(), uid, viewer)
	if errors.Is(err, repository.ErrAttachmentNotFound) {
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
func serveFile(w http.ResponseWriter, r *http.Request, f *os.File, name string, size int64) {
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
func previewContentType(f *os.File) string {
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
