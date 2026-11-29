package postsconfig

import (
	"testing"

	"kvmm/internal/domain"
)

func TestLikesPercentage(t *testing.T) {
	likes := domain.OnlineConfFlagSnapshot{Rollout: 50}
	// The specified hash puts user 3 in bucket 49 and user 1 in bucket 86.
	if !flagEnabled(likes, 3, domain.OnlineConfScopePosts, "likes_enabled") ||
		flagEnabled(likes, 1, domain.OnlineConfScopePosts, "likes_enabled") {
		t.Fatal("unexpected assignment at 50% rollout")
	}
	likes.Rollout = 49
	if flagEnabled(likes, 3, domain.OnlineConfScopePosts, "likes_enabled") {
		t.Fatal("a bucket equal to rollout must be disabled")
	}
}

func TestLikesPriority(t *testing.T) {
	if !flagEnabled(domain.OnlineConfFlagSnapshot{
		Rollout:    0,
		IncludeIDs: []int64{1},
	}, 1, domain.OnlineConfScopeFrontend, "demo_banner") {
		t.Fatal("include must enable a flag even with zero rollout")
	}

	if flagEnabled(domain.OnlineConfFlagSnapshot{
		Rollout:    100,
		IncludeIDs: []int64{1},
		ExcludeIDs: []int64{1},
	}, 1, domain.OnlineConfScopeFrontend, "demo_banner") {
		t.Fatal("exclude must have priority over include and rollout")
	}
}
