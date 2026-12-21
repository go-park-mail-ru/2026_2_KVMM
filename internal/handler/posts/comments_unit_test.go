package posts

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
	"kvmm/internal/domain"
	"kvmm/internal/repository"
	postusecase "kvmm/internal/usecase/post"
	"kvmm/internal/usecase/session"
)

type commentRepository struct {
	handlerPostRepository
	err     error
	created string
	limit   int
}

func (r *commentRepository) ListComments(_ context.Context, _, _ string, limit int) (domain.CommentsResponse, error) {
	r.limit = limit
	return domain.CommentsResponse{}, r.err
}
func (r *commentRepository) CreateComment(_ context.Context, _ string, _ int64, text string) error {
	r.created = text
	return r.err
}

type commentSession struct{}

func (commentSession) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("session")
	}
	return 1, "csrf", nil
}
func (commentSession) ValidateCSRF(_, token string) error {
	if token != "csrf" {
		return errors.New("csrf")
	}
	return nil
}
func TestCommentEndpoints(t *testing.T) {
	repo := &commentRepository{}
	h := NewPostHandler(postusecase.New(repo, session.New(commentSession{})))
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	run := func(method, path, id, body, cookie, csrf string, fn http.HandlerFunc) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r = mux.SetURLVars(r, map[string]string{"uid": id})
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "session_id", Value: cookie})
		}
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		fn(w, r)
		return w
	}
	if w := run("GET", "/", "bad", "", "", "", h.Comments); w.Code != 400 {
		t.Fatalf("uid=%d", w.Code)
	}
	for _, limit := range []string{"0", "51", "x"} {
		if w := run("GET", "/?limit="+limit, uid, "", "", "", h.Comments); w.Code != 400 {
			t.Fatalf("limit=%s %d", limit, w.Code)
		}
	}
	if w := run("GET", "/?limit=5", uid, "", "", "", h.Comments); w.Code != 200 || repo.limit != 5 {
		t.Fatalf("list=%d limit=%d", w.Code, repo.limit)
	}
	repo.err = repository.ErrInvalidCommentCursor
	if w := run("GET", "/", uid, "", "", "", h.Comments); w.Code != 400 {
		t.Fatalf("cursor=%d", w.Code)
	}
	repo.err = nil
	for _, tc := range []struct {
		body, cookie, csrf string
		status             int
	}{{"{", "valid", "csrf", 400}, {`{"text":""}`, "valid", "csrf", 400}, {`{"text":"hi"}`, "", "", 401}, {`{"text":"hi"}`, "valid", "bad", 403}, {`{"text":" hello "}`, "valid", "csrf", 201}} {
		w := run("POST", "/", uid, tc.body, tc.cookie, tc.csrf, h.CreateComment)
		if w.Code != tc.status {
			t.Fatalf("body=%s status=%d response=%s", tc.body, w.Code, w.Body.String())
		}
	}
	if repo.created != "hello" {
		t.Fatalf("created=%q", repo.created)
	}
}
