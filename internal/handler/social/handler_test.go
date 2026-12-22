package social

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kvmm/internal/usecase/session"
	socialusecase "kvmm/internal/usecase/social"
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

func TestDecodeWeeklyAction(t *testing.T) {
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"escaped emoji", `{"action":"answer","text":"` + strings.Repeat(`\ud83d\ude00`, 500) + `"}`, true},
		{"oversized body", `{"action":"answer","text":"` + strings.Repeat("x", 8192) + `"}`, false},
		{"oversized trailing whitespace", `{"action":"skip"}` + strings.Repeat(" ", 8192), false},
		{"second JSON value", `{"action":"skip"} {}`, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/api/profile/weekly", strings.NewReader(tt.body))
			var in socialusecase.Input
			if err := decodeWeeklyAction(httptest.NewRecorder(), r, &in); (err == nil) != tt.ok {
				t.Fatalf("decodeWeeklyAction returned %v, want success=%v", err, tt.ok)
			}
		})
	}
}

func TestSocialFeatureGatesAndAuthorization(t *testing.T) {
	s := socialusecase.New(nil, nil, nil)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(202) })
	h := New(s, session.New(privacySession{}), nil).Handler(next)
	run := func(method, path, cookie, csrf, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: "session_id", Value: cookie})
		}
		r.Header.Set("X-CSRF-Token", csrf)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := run("GET", "/api/profile/settings", "", "", ""); got != 401 {
		t.Fatalf("no session=%d", got)
	}
	if got := run("GET", "/api/profile/settings", "valid", "", ""); got != 503 {
		t.Fatalf("no configuration=%d", got)
	}
	if got := run("PATCH", "/api/profile/settings/general", "valid", "bad", `{}`); got != 403 {
		t.Fatalf("csrf=%d", got)
	}
	if got := run("GET", "/api/profiles/abc/interests", "valid", "", ""); got != 200 {
		t.Fatalf("disabled interests=%d", got)
	}
	if got := run("POST", "/api/profile/interests", "valid", "csrf", `{}`); got != 403 {
		t.Fatalf("disabled mutation=%d", got)
	}
}
