package attachment

import (
	"bytes"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/repository"
	attachmentusecase "kvmm/internal/usecase/attachment"
	"kvmm/internal/usecase/session"
)

type uploadSession struct{}

func (uploadSession) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("session")
	}
	return 7, "csrf", nil
}
func (uploadSession) ValidateCSRF(_, token string) error {
	if token != "csrf" {
		return errors.New("csrf")
	}
	return nil
}
func TestUploadAndDownloadHandlers(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	dir := t.TempDir()
	h := New(attachmentusecase.New(repository.NewAttachmentRepository(pool, dir), session.New(uploadSession{})))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	upload := func(cookie, csrf, content string, withFile bool) *httptest.ResponseRecorder {
		var b bytes.Buffer
		form := multipart.NewWriter(&b)
		if withFile {
			f, e := form.CreateFormFile("file", "example.txt")
			if e != nil {
				t.Fatal(e)
			}
			_, _ = f.Write([]byte(content))
		}
		_ = form.Close()
		r := httptest.NewRequest("POST", "/api/attachments", &b)
		r.Header.Set("Content-Type", form.FormDataContentType())
		r.Header.Set("X-CSRF-Token", csrf)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "session_id", Value: cookie})
		}
		w := httptest.NewRecorder()
		h.Upload(w, r)
		return w
	}
	if w := upload("", "", "x", true); w.Code != 401 {
		t.Fatalf("auth=%d", w.Code)
	}
	if w := upload("valid", "bad", "x", true); w.Code != 403 {
		t.Fatalf("csrf=%d", w.Code)
	}
	if w := upload("valid", "csrf", "", false); w.Code != 400 {
		t.Fatalf("missing=%d", w.Code)
	}
	if w := upload("valid", "csrf", "", true); w.Code != 400 {
		t.Fatalf("empty=%d", w.Code)
	}
	pool.ExpectBegin()
	pool.ExpectQuery("INSERT INTO media").WithArgs(pgxmock.AnyArg()).WillReturnRows(pgxmock.NewRows([]string{"id", "uid"}).AddRow(int64(1), uid))
	pool.ExpectExec("INSERT INTO attachment").WithArgs(int64(1), int64(7), "example.txt", int64(5), pgxmock.AnyArg()).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	pool.ExpectCommit()
	if w := upload("valid", "csrf", "hello", true); w.Code != 201 || !strings.Contains(w.Body.String(), uid) {
		t.Fatalf("upload=%d %s", w.Code, w.Body.String())
	}
	if err = os.WriteFile(filepath.Join(dir, "download"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	download := func(id string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/attachments/"+id, nil)
		r = mux.SetURLVars(r, map[string]string{"uid": id})
		w := httptest.NewRecorder()
		h.Download(w, r)
		return w
	}
	if w := download("bad"); w.Code != 404 {
		t.Fatalf("invalid=%d", w.Code)
	}
	pool.ExpectQuery("SELECT m.uid::text,a.file_name").WithArgs(uid, int64(0)).WillReturnError(pgx.ErrNoRows)
	if w := download(uid); w.Code != 404 {
		t.Fatalf("missing=%d", w.Code)
	}
	pool.ExpectQuery("SELECT m.uid::text,a.file_name").WithArgs(uid, int64(0)).WillReturnRows(pgxmock.NewRows([]string{"uid", "name", "size", "storage"}).AddRow(uid, "example.txt", int64(5), "download"))
	if w := download(uid); w.Code != 200 || w.Body.String() != "hello" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("download=%d %s", w.Code, w.Body.String())
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
