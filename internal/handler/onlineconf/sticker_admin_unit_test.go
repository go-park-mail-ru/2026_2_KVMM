package onlineconf

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/repository"
	stickerusecase "kvmm/internal/usecase/sticker"
)

func TestStickerAdminListingAndPublication(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	h := NewHandler(stickerAuthStub{})
	h.SetStickers(stickerusecase.NewAdministration(stickerAuthStub{}, nil, repository.NewStickerRepository(pool)))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	w := httptest.NewRecorder()
	pool.ExpectQuery("SELECT p.id,p.uid::text").WithArgs(int64(0), true, false).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "name", "published", "cover", "installed"}))
	h.StickerPacks(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"packs":[]`) {
		t.Fatalf("list=%d %s", w.Code, w.Body.String())
	}
	run := func(id, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPatch, "/", strings.NewReader(body))
		r = mux.SetURLVars(r, map[string]string{"uid": id})
		w := httptest.NewRecorder()
		h.SetStickerPackPublished(w, r)
		return w
	}
	if w := run("bad", `{"published":true}`); w.Code != 400 {
		t.Fatalf("invalid uid=%d", w.Code)
	}
	if w := run(uid, `{}`); w.Code != 400 {
		t.Fatalf("missing published=%d", w.Code)
	}
	pool.ExpectExec("UPDATE sticker_pack SET published").WithArgs(uid, true).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if w := run(uid, `{"published":true}`); w.Code != 404 {
		t.Fatalf("missing=%d", w.Code)
	}
	pool.ExpectExec("UPDATE sticker_pack SET published").WithArgs(uid, false).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if w := run(uid, `{"published":false}`); w.Code != 204 {
		t.Fatalf("hide=%d", w.Code)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
