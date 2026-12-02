package domain

import "testing"

// TestFeatureFlagBucket проверяет постоянство и границы корзины раскатки.
func TestFeatureFlagBucket(t *testing.T) {
	first := FeatureFlagBucket(3, OnlineConfScopePosts, "likes_enabled")
	second := FeatureFlagBucket(3, OnlineConfScopePosts, "likes_enabled")

	if first != second {
		t.Fatalf("bucket must be stable: first=%d second=%d", first, second)
	}
	if first < 0 || first > 99 {
		t.Fatalf("bucket must be in range 0..99, got %d", first)
	}
}
