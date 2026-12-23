package profile

import (
	"context"
	"testing"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/socialprivacy"
)

type popularStore struct{ directoryStore }

func (popularStore) ListPopular(context.Context, string, int) ([]domain.Profile, string, bool, error) {
	secret := "secret"
	return []domain.Profile{{UID: "hidden", Surname: &secret}, {UID: "blocked"}, {UID: "missing"}}, "next", true, nil
}

type popularPolicies struct{}

func (popularPolicies) Policies(context.Context, int64, []string) ([]domain.SocialPrivacyPolicy, error) {
	return []domain.SocialPrivacyPolicy{{UID: "hidden", Visibility: map[string]string{"surname": "friends"}}, {UID: "blocked", Blocked: true}}, nil
}
func TestPopularAppliesGuestPolicyBeforePaginationResponse(t *testing.T) {
	directory := NewDirectory(popularStore{}, socialprivacy.New(popularPolicies{}))
	items, next, more, err := directory.ListPopular(context.Background(), "", 3)
	if err != nil || len(items) != 1 || items[0].UID != "hidden" || items[0].Surname != nil || next != "next" || !more {
		t.Fatalf("items=%+v next=%q more=%v err=%v", items, next, more, err)
	}
}
