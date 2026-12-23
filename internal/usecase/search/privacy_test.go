package search

import (
	"context"
	"errors"
	"testing"

	"kvmm/internal/domain"
	sessionusecase "kvmm/internal/usecase/session"
)

type privacySearchRepo struct{ Repository }

func (privacySearchRepo) SearchProfiles(context.Context, string, int, int) ([]domain.ShortProfile, string, bool, error) {
	secret := "Secret"
	return []domain.ShortProfile{{UID: "one", Nickname: "alice", ProfileName: &secret}, {UID: "two", Nickname: "blocked"}}, "next", true, nil
}

type privacySession struct{}

func (privacySession) Read(token string) (int64, string, error) {
	if token != "valid" {
		return 0, "", errors.New("session")
	}
	return 7, "csrf", nil
}
func (privacySession) ValidateCSRF(string, string) error { return nil }
func TestProfilesPrivacy(t *testing.T) {
	u := New(privacySearchRepo{})
	u.Sessions = sessionusecase.New(privacySession{})
	u.ReadVisibleProfiles = func(_ context.Context, ids []string, viewer int64, preview string) ([]domain.VisibleProfile, error) {
		if len(ids) != 2 || viewer != 7 || preview != "friend" {
			t.Fatalf("ids=%v viewer=%d preview=%s", ids, viewer, preview)
		}
		return []domain.VisibleProfile{{Profile: domain.Profile{UID: "one"}, ProfileNameHidden: true}, {Profile: domain.Profile{UID: "two"}, InteractionDisabled: true}}, nil
	}
	out, err := u.Profiles(context.Background(), "alice", 0, 10, "valid", "friend")
	if err != nil || len(out.Profiles) != 1 || out.Profiles[0].ProfileName != nil {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	out, err = u.Profiles(context.Background(), "Secret", 0, 10, "valid", "friend")
	if err != nil || len(out.Profiles) != 0 {
		t.Fatalf("hidden match out=%+v err=%v", out, err)
	}
	u.ReadVisibleProfiles = func(context.Context, []string, int64, string) ([]domain.VisibleProfile, error) {
		return nil, errors.New("privacy unavailable")
	}
	if _, err = u.Profiles(context.Background(), "alice", 0, 10, "valid", "friend"); err == nil {
		t.Fatal("privacy error ignored")
	}
}
