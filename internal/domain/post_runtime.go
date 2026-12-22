package domain

import "slices"

type PostRuntimeValues struct {
	MaxTextLength int  `json:"max_text_length"`
	LikesEnabled  bool `json:"likes_enabled"`
}

func FlagEnabled(f OnlineConfFlagSnapshot, userID int64, scope OnlineConfScope, name string) bool {
	if slices.Contains(f.ExcludeIDs, userID) {
		return false
	}
	if slices.Contains(f.IncludeIDs, userID) {
		return true
	}
	bucket := FeatureFlagBucket(userID, scope, name)
	return bucket < f.Rollout
}
