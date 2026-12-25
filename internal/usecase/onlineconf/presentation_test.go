package onlineconf

import (
	"kvmm/internal/domain"
	"testing"
)

func TestPresentationFlagIsIndividual(t *testing.T) {
	zero, one := 0, 1
	req := domain.CreateOnlineConfEntryRequest{Scope: domain.OnlineConfScopeFrontend, Name: "demo_feed", Kind: domain.OnlineConfEntryFlag, Rollout: &zero, Include: []string{"one"}}
	if err := validateNewEntry(req); err != nil {
		t.Fatal(err)
	}
	req.Rollout = &one
	if validateNewEntry(req) == nil {
		t.Fatal("percentage rollout allowed")
	}
	req.Rollout = &zero
	req.Include = append(req.Include, "two")
	if validateNewEntry(req) == nil {
		t.Fatal("multiple screens allowed")
	}
}
