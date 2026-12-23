package sticker

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/repository"
	"kvmm/internal/usecase/session"
	stickerusecase "kvmm/internal/usecase/sticker"
)

type stickerSession struct{}

func (stickerSession) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("session")
	}
	return 7, "csrf", nil
}
func (stickerSession) ValidateCSRF(_, token string) error {
	if token != "csrf" {
		return errors.New("csrf")
	}
	return nil
}
func TestStickerHandlers(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	h := New(stickerusecase.NewUser(repository.NewStickerRepository(pool), session.New(stickerSession{})))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	run := func(method, path, cookie, csrf, id string, fn http.HandlerFunc) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "session_id", Value: cookie})
		}
		r.Header.Set("X-CSRF-Token", csrf)
		r = mux.SetURLVars(r, map[string]string{"uid": id})
		w := httptest.NewRecorder()
		fn(w, r)
		return w
	}
	if w := run("GET", "/", "", "", "", h.List); w.Code != 401 {
		t.Fatalf("list auth: %d", w.Code)
	}
	pool.ExpectQuery("SELECT p.id,p.uid::text").WithArgs(int64(7), false, false).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "name", "published", "cover", "installed"}))
	if w := run("GET", "/", "valid", "", "", h.List); w.Code != 200 || !strings.Contains(w.Body.String(), `"packs":[]`) {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	pool.ExpectQuery("SELECT p.id,p.uid::text").WithArgs(int64(7), false, true).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "name", "published", "cover", "installed"}))
	if w := run("GET", "/", "valid", "", "", h.Mine); w.Code != 200 {
		t.Fatalf("mine: %d %s", w.Code, w.Body.String())
	}
	if w := run("PUT", "/", "valid", "bad", uid, h.Change); w.Code != 403 {
		t.Fatalf("csrf: %d", w.Code)
	}
	if w := run("PUT", "/", "valid", "csrf", "bad", h.Change); w.Code != 400 {
		t.Fatalf("uid: %d", w.Code)
	}
	pool.ExpectQuery("SELECT id FROM sticker_pack").WithArgs(uid).WillReturnError(pgx.ErrNoRows)
	if w := run("PUT", "/", "valid", "csrf", uid, h.Change); w.Code != 404 {
		t.Fatalf("missing: %d", w.Code)
	}
	pool.ExpectQuery("SELECT id FROM sticker_pack").WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	pool.ExpectExec("INSERT INTO profile_sticker_pack").WithArgs(int64(7), int64(3)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	if w := run("PUT", "/", "valid", "csrf", uid, h.Change); w.Code != 204 {
		t.Fatalf("install: %d %s", w.Code, w.Body.String())
	}
	pool.ExpectExec("DELETE FROM profile_sticker_pack").WithArgs(int64(7), uid).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	if w := run("DELETE", "/", "valid", "csrf", uid, h.Change); w.Code != 204 {
		t.Fatalf("uninstall: %d", w.Code)
	}
	if w := run("GET", "/", "valid", "", "bad", h.Detail); w.Code != 400 {
		t.Fatalf("detail uid: %d", w.Code)
	}
	pool.ExpectQuery("SELECT p.id,p.uid::text").WithArgs(int64(7), uid).WillReturnError(pgx.ErrNoRows)
	if w := run("GET", "/", "valid", "", uid, h.Detail); w.Code != 404 {
		t.Fatalf("detail missing: %d", w.Code)
	}
	pool.ExpectQuery("SELECT p.id,p.uid::text").WithArgs(int64(7), uid).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "name", "published", "cover", "installed"}).AddRow(int64(3), uid, "Cats", true, 0, true))
	pool.ExpectQuery("SELECT uid::text,sticker_path").WithArgs(int64(3)).WillReturnRows(pgxmock.NewRows([]string{"uid", "path", "description"}).AddRow("sticker", "/cat.png", "cat"))
	if w := run("GET", "/", "valid", "", uid, h.Detail); w.Code != 200 || !strings.Contains(w.Body.String(), "/cat.png") {
		t.Fatalf("detail: %d %s", w.Code, w.Body.String())
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
