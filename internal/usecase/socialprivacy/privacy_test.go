package socialprivacy

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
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

func project(r *http.Request, data any, db pgxmock.PgxPoolIface, sessions *session.UseCase) bool {
	return New(repository.NewSocialPrivacyRepository(db)).Project(r.Context(), r.URL.Path, r.URL.Query().Get("preview"), data, func() int64 {
		if token := helpers.SessionCookie(r); token != "" {
			if id, _, err := sessions.Read(token); err == nil {
				return id
			}
		}
		return 0
	})
}
