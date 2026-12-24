package repository

import (
	"context"
	"testing"

	"github.com/pashagolub/pgxmock/v4"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/socialprivacy"
)

func TestProjectPublicProfile(t *testing.T) {
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	pool := newMockPool(t)
	name := "Private"
	age := 27
	profile := domain.Profile{UID: uid, Nickname: "nick", ProfileName: &name, Email: &name}
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(7), []string{uid}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility", "allowed"}).AddRow(uid, true, false, false, false, "nick", &age, map[string]string{"profile_name": "self", "age": "all"}, true))
	result, err := socialprivacy.New(NewSocialPrivacyRepository(pool)).ProjectPublicProfile(context.Background(), profile, 7, "public")
	if err != nil || result.ProfileName != nil || result.Email != nil || result.Age == nil || *result.Age != age {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
