package socialprivacy

import (
	"context"
	"errors"
	"testing"

	"kvmm/internal/domain"
)

type policies struct {
	rows []domain.SocialPrivacyPolicy
	err  error
}

func (p policies) Policies(context.Context, int64, []string) ([]domain.SocialPrivacyPolicy, error) {
	return p.rows, p.err
}

func TestTypedProjection(t *testing.T) {
	ctx := context.Background()
	secret := "secret"
	u := New(policies{rows: []domain.SocialPrivacyPolicy{{UID: "owner", Owner: true, Visibility: map[string]string{"city": "friends", "communities": "self"}}, {UID: "blocked", Blocked: true, Mine: true}}})
	profiles := []domain.Profile{{UID: "owner", City: &secret, Email: &secret}, {UID: "blocked", PhoneNumber: &secret}, {UID: "missing", ProfileName: &secret}}
	out, err := u.VisibleProfiles(ctx, profiles, 7, "friend")
	if err != nil || len(out) != 3 || out[0].Profile.City == nil || out[0].Profile.Email != nil || !out[1].BlockedByMe || out[1].Profile.PhoneNumber != nil || !out[2].InteractionDisabled || out[2].Profile.ProfileName != nil {
		t.Fatalf("projection=%+v err=%v", out, err)
	}
	if ok, err := u.CanView(ctx, 7, "owner", "public", "communities"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if profiles[0].Email == nil {
		t.Fatal("input modified")
	}
}
func TestShortProfilesFailClosed(t *testing.T) {
	ctx := context.Background()
	secret := "secret"
	cards := []domain.ShortProfile{{UID: "missing", Surname: &secret}}
	out, err := New(policies{}).ProjectShortProfiles(ctx, domain.PrivacyViewer{}, cards)
	if err != nil || len(out) != 1 || out[0].Surname != nil || !out[0].InteractionDisabled {
		t.Fatal(out, err)
	}
	failure := errors.New("storage")
	if out, err = New(policies{err: failure}).ProjectShortProfiles(ctx, domain.PrivacyViewer{}, cards); out != nil || !errors.Is(err, failure) {
		t.Fatal(out, err)
	}
}
