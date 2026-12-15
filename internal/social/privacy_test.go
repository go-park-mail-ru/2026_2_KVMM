package social

import (
	"context"
	"kvmm/internal/usecase/session"
	"net/http"
	"net/http/httptest"
	"testing"
)

type viewerSession int64

func (v viewerSession) Read(string) (int64, string, error) { return int64(v), "csrf", nil }
func (v viewerSession) ValidateCSRF(string, string) error  { return nil }

func verifyVisibility(t *testing.T, s *Service, owner, friend, other int64) {
	t.Helper()
	ctx := context.Background()
	if err := s.save(ctx, owner, s.conf.Load(), "privacy", object{"profile_name": "friends", "surname": "self", "age": "all", "birthday": "self", "interests": "self"}); err != nil {
		t.Fatal(err)
	}
	var uid string
	if err := s.db.QueryRow(ctx, "SELECT uid::text FROM profile WHERE id=$1", owner).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{owner, friend, other} {
		r := httptest.NewRequest("GET", "/api/profiles/find?preview=friend", nil)
		if id == owner {
			r = httptest.NewRequest("GET", "/api/profiles/find", nil)
		}
		r.AddCookie(&http.Cookie{Name: "session_id", Value: "test"})
		profile := object{"uid": uid, "nickname": "tester", "email": "private", "phone_number": "private", "profile_name": "given", "surname": "secret", "birthday": "private"}
		author := object{"name": "secret given", "type": "profile"}
		data := object{"profiles": []any{profile}, "post": object{"author_profile_uid": uid, "author": author}, "profile_uid": uid, "interests": []any{"private"}}
		if !project(r, data, s.db, session.New(viewerSession(id))) {
			t.Fatal("privacy lookup failed")
		}
		if (profile["profile_name"] != nil) != (id != other) || profile["age"] == nil {
			t.Fatal("friends or age visibility")
		}
		if id != owner {
			for _, k := range []string{"email", "phone_number", "surname", "birthday"} {
				if _, present := profile[k]; present {
					t.Fatal("private field returned", k)
				}
			}
			if len(data["interests"].([]any)) != 0 || author["name"] == "secret given" {
				t.Fatal("nested profile leak")
			}
		}
	}
}
