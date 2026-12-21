package social

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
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
func TestPrivacyProjection(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	sessionUC := session.New(privacySession{})
	r := httptest.NewRequest("GET", "/api/profiles/find", nil)
	r.AddCookie(&http.Cookie{Name: "session_id", Value: "valid"})
	data := object{"uid": uid, "nickname": "bob", "email": "private", "phone_number": "private", "profile_name": "secret", "surname": "secret", "age": 50, "online": true, "interests": []any{"private"}}
	age := 25
	policy := map[string]string{"profile_name": "self", "surname": "self", "interests": "self", "age": "all"}
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(7), []string{uid}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility"}).AddRow(uid, false, false, true, true, "bob", &age, policy))
	if !project(r, data, pool, sessionUC) {
		t.Fatal("projection failed")
	}
	for _, key := range []string{"email", "phone_number", "profile_name", "surname", "online"} {
		if _, ok := data[key]; ok {
			t.Fatalf("private field %s retained: %v", key, data)
		}
	}
	if data["interaction_disabled"] != true || data["blocked_by_me"] != true || len(data["interests"].([]any)) != 0 {
		t.Fatalf("projection=%v", data)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestSocialFeatureGatesAndAuthorization(t *testing.T) {
	s := New(nil, session.New(privacySession{}))
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(202) })
	h := s.Handler(next)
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

func TestPrivacySearchAndSubscriptions(t *testing.T) {
	pool, err := pgxmock.NewPool()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	sessions := session.New(privacySession{})
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	age := 25
	policy := map[string]string{"profile_name": "self", "surname": "self", "patronymic": "self", "communities": "self"}
	row := func() *pgxmock.Rows {
		return pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility"}).AddRow(uid, false, false, false, false, "bob", &age, policy)
	}
	r := httptest.NewRequest("GET", "/api/profiles/search", nil)
	r.AddCookie(&http.Cookie{Name: "session_id", Value: "valid"})
	data := object{"query": "secret", "profiles": []any{object{"uid": uid, "nickname": "bob", "profile_name": "secret"}}}
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(7), []string{uid}).WillReturnRows(row())
	if !project(r, data, pool, sessions) || len(data["profiles"].([]any)) != 0 {
		t.Fatalf("search=%v", data)
	}
	r = httptest.NewRequest("GET", "/api/communities/subscriptions/"+uid, nil)
	r.AddCookie(&http.Cookie{Name: "session_id", Value: "valid"})
	data = object{"communities": []any{"private"}, "has_more": true}
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(7), []string{uid}).WillReturnRows(row())
	if !project(r, data, pool, sessions) || len(data["communities"].([]any)) != 0 || data["has_more"] != false {
		t.Fatalf("subscriptions=%v", data)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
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
