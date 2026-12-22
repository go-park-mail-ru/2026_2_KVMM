package socialprivacy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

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

func TestProtectHTTPResponses(t *testing.T) {
	sessions := session.New(privacySession{})
	for _, tc := range []struct {
		name, path, contentType, body string
		status, want                  int
		cache                         string
	}{{"media passthrough", "/api/media/a", "image/png", "image", 200, 200, ""}, {"json success", "/api/feed", "application/json", `{"posts":[]}`, 200, 200, "private, no-store"}, {"json created", "/api/posts", "application/json", `{"ok":true}`, 201, 201, "private, no-store"}, {"malformed", "/api/feed", "application/json", `{`, 200, 500, ""}, {"upstream error", "/api/feed", "application/json", `{"error":"x"}`, 404, 404, ""}, {"other content", "/api/feed", "text/plain", "text", 200, 200, ""}} {
		t.Run(tc.name, func(t *testing.T) {
			next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			w := httptest.NewRecorder()
			Protect(next, nil, sessions).ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			if w.Code != tc.want || w.Header().Get("Cache-Control") != tc.cache {
				t.Fatalf("status=%d cache=%q body=%s", w.Code, w.Header().Get("Cache-Control"), w.Body.String())
			}
		})
	}
}
