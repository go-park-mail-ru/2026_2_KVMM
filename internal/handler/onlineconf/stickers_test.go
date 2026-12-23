package onlineconf

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"kvmm/internal/domain"
	"kvmm/internal/storage"
	onlineconfusecase "kvmm/internal/usecase/onlineconf"
	sessionusecase "kvmm/internal/usecase/session"
	stickerusecase "kvmm/internal/usecase/sticker"
)

type stickerAuthStub struct {
	onlineConfUseCaseStub
	err error
}

func (s stickerAuthStub) AuthorizeStickerWrite(context.Context, string, string) error { return s.err }

type stickerRepoStub struct{ called bool }

func (s *stickerRepoStub) CreatePack(_ context.Context, name string, paths []string, cover int) (domain.StickerPack, error) {
	s.called = true
	return domain.StickerPack{Name: name, Published: true}, nil
}
func stickerRequest(t *testing.T) *http.Request {
	t.Helper()
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("name", "Пак")
	_ = form.WriteField("cover_index", "0")
	for i := 0; i < 3; i++ {
		f, err := form.CreateFormFile("stickers", "sticker.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(img.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/onlineconf/admin/sticker-packs", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
	req.Header.Set("X-CSRF-Token", "csrf")
	return req
}
func TestStickerPackCreateAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{{"non-admin", onlineconfusecase.ErrForbidden, http.StatusForbidden}, {"csrf", sessionusecase.ErrInvalidCSRF, http.StatusForbidden}, {"no session", sessionusecase.ErrUnauthorized, http.StatusUnauthorized}} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &stickerRepoStub{}
			h := NewHandler(stickerAuthStub{err: tc.err})
			h.SetStickers(stickerusecase.NewAdministration(stickerAuthStub{err: tc.err}, stickerusecase.NewAdmin(repo, storage.StickerDirectory(t.TempDir())), nil))
			w := httptest.NewRecorder()
			h.CreateStickerPack(w, stickerRequest(t))
			if w.Code != tc.status || repo.called {
				t.Fatalf("status=%d created=%v", w.Code, repo.called)
			}
		})
	}
	repo := &stickerRepoStub{}
	h := NewHandler(stickerAuthStub{})
	h.SetStickers(stickerusecase.NewAdministration(stickerAuthStub{}, stickerusecase.NewAdmin(repo, storage.StickerDirectory(t.TempDir())), nil))
	w := httptest.NewRecorder()
	h.CreateStickerPack(w, stickerRequest(t))
	if w.Code != http.StatusCreated || !repo.called {
		t.Fatalf("status=%d created=%v body=%s", w.Code, repo.called, w.Body.String())
	}
}
