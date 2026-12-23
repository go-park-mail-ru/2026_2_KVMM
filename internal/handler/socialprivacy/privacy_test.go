package socialprivacy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/session"
)

type privacySession struct{}

func (privacySession) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("session")
	}
	return 7, "csrf", nil
}
func (privacySession) ValidateCSRF(_, token string) error {
	if token != "csrf" {
		return errors.New("csrf")
	}
	return nil
}

func TestViewerBeforeHandler(t *testing.T) {
	for _, tc := range []struct {
		path, token string
		id          int64
		public      bool
	}{
		{"/api/feed", "valid", 7, true}, {"/api/posts", "invalid", 0, true}, {"/api/profiles/popular", "", 0, true}, {"/api/media/a", "valid", 0, false}, {"/api/chats/ws", "", 0, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				viewer, ok := domain.PrivacyViewerFromContext(r.Context())
				if ok != tc.public || viewer.ID != tc.id || ok && viewer.Preview != "friend" {
					t.Fatalf("viewer=%+v present=%v", viewer, ok)
				}
				w.WriteHeader(http.StatusCreated)
			})
			req := httptest.NewRequest("GET", tc.path+"?preview=friend", nil)
			req.AddCookie(&http.Cookie{Name: "session_id", Value: tc.token})
			w := httptest.NewRecorder()
			Protect(handler, session.New(privacySession{})).ServeHTTP(w, req)
			if w.Code != 201 || (w.Header().Get("Cache-Control") == "private, no-store") != tc.public {
				t.Fatal(w.Result())
			}
		})
	}
}
