package search

import (
	"context"
	"errors"
	"testing"

	"kvmm/internal/domain"
)

type searchStub struct {
	Repository
	err error
}

func (s searchStub) SearchProfiles(_ context.Context, _ string, _, _ int) ([]domain.ShortProfile, string, bool, error) {
	return []domain.ShortProfile{{UID: "one"}, {UID: "two"}}, "next", true, s.err
}
func (s searchStub) SearchCommunities(_ context.Context, _ string, _, _ int) ([]domain.Community, string, bool, error) {
	return []domain.Community{{Name: "Go"}}, "next", true, s.err
}
func TestSearchProfilesAndAvatars(t *testing.T) {
	ctx := context.Background()
	u := New(searchStub{})
	u.ReadVisibleProfiles = func(_ context.Context, ids []string, _ int64, _ string) ([]domain.VisibleProfile, error) {
		if len(ids) != 2 || ids[0] != "one" {
			t.Fatalf("ids=%v", ids)
		}
		return []domain.VisibleProfile{{Profile: domain.Profile{UID: "one", AvatarURLs: []string{"/avatar"}}}, {Profile: domain.Profile{UID: "two"}}}, nil
	}
	got, err := u.Profiles(ctx, "alice", 0, 10)
	if err != nil || got.Query != "alice" || !got.HasMore || got.NextCursor != "next" || got.Profiles[0].AvatarURL == nil || *got.Profiles[0].AvatarURL != "/avatar" || got.Profiles[1].AvatarURL != nil {
		t.Fatalf("profiles=%+v err=%v", got, err)
	}
	u.ReadVisibleProfiles = func(context.Context, []string, int64, string) ([]domain.VisibleProfile, error) {
		return nil, errors.New("profiles")
	}
	if _, err = u.Profiles(ctx, "q", 0, 10); err == nil {
		t.Fatal("profile failure ignored")
	}
	u = New(searchStub{err: errors.New("search")})
	if _, err = u.Profiles(ctx, "q", 0, 10); err == nil {
		t.Fatal("search failure ignored")
	}
	if _, err = u.Communities(ctx, "q", 0, 10); err == nil {
		t.Fatal("community failure ignored")
	}
	u = New(searchStub{})
	c, err := u.Communities(ctx, "go", 0, 5)
	if err != nil || c.Query != "go" || len(c.Communities) != 1 || !c.HasMore {
		t.Fatalf("communities=%+v err=%v", c, err)
	}
}

func TestBackfillStopsAtFailure(t *testing.T) {
	failure := errors.New("offline")
	load := func(ctx context.Context, offset, limit int) ([]int, error) {
		if offset == 0 {
			return make([]int, limit), nil
		}
		if offset != BackfillPageSize {
			t.Fatalf("offset=%d", offset)
		}
		return []int{1}, nil
	}
	count, err := Backfill(context.Background(), load, func(ctx context.Context, page []int) error {
		if len(page) == 1 {
			return failure
		}
		return nil
	})
	if count != BackfillPageSize || !errors.Is(err, failure) {
		t.Fatal(count, err)
	}
}
