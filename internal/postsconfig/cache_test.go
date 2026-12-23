package postsconfig

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"kvmm/internal/domain"
)

func TestLikesPercentage(t *testing.T) {
	likes := domain.OnlineConfFlagSnapshot{Rollout: 50}
	// Указанный хеш помещает пользователя 3 в группу 49, а пользователя 1 — в группу 86.
	if !domain.FlagEnabled(likes, 3, domain.OnlineConfScopePosts, "likes_enabled") ||
		domain.FlagEnabled(likes, 1, domain.OnlineConfScopePosts, "likes_enabled") {
		t.Fatal("unexpected assignment at 50% rollout")
	}
	likes.Rollout = 49
	if domain.FlagEnabled(likes, 3, domain.OnlineConfScopePosts, "likes_enabled") {
		t.Fatal("a bucket equal to rollout must be disabled")
	}
}

func TestLikesPriority(t *testing.T) {
	if !domain.FlagEnabled(domain.OnlineConfFlagSnapshot{
		Rollout:    0,
		IncludeIDs: []int64{1},
	}, 1, domain.OnlineConfScopeFrontend, "demo_banner") {
		t.Fatal("include must enable a flag even with zero rollout")
	}

	if domain.FlagEnabled(domain.OnlineConfFlagSnapshot{
		Rollout:    100,
		IncludeIDs: []int64{1},
		ExcludeIDs: []int64{1},
	}, 1, domain.OnlineConfScopeFrontend, "demo_banner") {
		t.Fatal("exclude must have priority over include and rollout")
	}
}

func TestCacheRefreshValuesAndRuntime(t *testing.T) {
	calls := make([]domain.OnlineConfScope, 0, 2)
	cache := New(func(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
		calls = append(calls, scope)
		if scope == domain.OnlineConfScopePosts {
			return domain.OnlineConfSnapshot{Scope: scope, Configs: map[string]json.RawMessage{"max_text_length": json.RawMessage("42")}, Flags: map[string]domain.OnlineConfFlagSnapshot{"likes_enabled": {Rollout: 0, IncludeIDs: []int64{7}}}}, nil
		}
		return domain.OnlineConfSnapshot{Scope: scope, Configs: map[string]json.RawMessage{"setting": json.RawMessage(`"value"`)}, Flags: map[string]domain.OnlineConfFlagSnapshot{"banner": {Rollout: 100}}}, nil
	})
	if got := cache.Values(7); got.MaxTextLength != DefaultMaxTextLength || !got.LikesEnabled {
		t.Fatalf("Values(before refresh) = %+v", got)
	}
	if err := cache.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0] != domain.OnlineConfScopePosts || calls[1] != domain.OnlineConfScopeFrontend {
		t.Fatalf("fetch calls = %v", calls)
	}
	if got := cache.Values(7); got.MaxTextLength != 42 || !got.LikesEnabled {
		t.Fatalf("Values(included) = %+v", got)
	}
	if got := cache.Values(8); got.MaxTextLength != 42 || got.LikesEnabled {
		t.Fatalf("Values(not included) = %+v", got)
	}
	runtime := cache.Runtime(7)
	if runtime["max_text_length"] != 42 || runtime["likes_enabled"] != true || string(runtime["frontend.setting"].(json.RawMessage)) != `"value"` || runtime["frontend.banner"] != true {
		t.Fatalf("Runtime() = %#v", runtime)
	}
}

func TestCacheRefreshValidation(t *testing.T) {
	cases := []struct {
		name  string
		fetch func(context.Context, domain.OnlineConfScope) (domain.OnlineConfSnapshot, error)
	}{
		{name: "posts error", fetch: func(context.Context, domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
			return domain.OnlineConfSnapshot{}, errors.New("unavailable")
		}},
		{name: "wrong posts scope", fetch: func(_ context.Context, _ domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
			return domain.OnlineConfSnapshot{Scope: domain.OnlineConfScopeAuth}, nil
		}},
		{name: "invalid limit", fetch: func(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
			if scope == domain.OnlineConfScopePosts {
				return domain.OnlineConfSnapshot{Scope: scope, Configs: map[string]json.RawMessage{"max_text_length": json.RawMessage("0")}}, nil
			}
			return domain.OnlineConfSnapshot{Scope: scope}, nil
		}},
		{name: "invalid rollout", fetch: func(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
			if scope == domain.OnlineConfScopePosts {
				return domain.OnlineConfSnapshot{Scope: scope, Flags: map[string]domain.OnlineConfFlagSnapshot{"likes_enabled": {Rollout: 101}}}, nil
			}
			return domain.OnlineConfSnapshot{Scope: scope}, nil
		}},
		{name: "frontend error", fetch: func(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
			if scope == domain.OnlineConfScopePosts {
				return domain.OnlineConfSnapshot{Scope: scope}, nil
			}
			return domain.OnlineConfSnapshot{}, errors.New("unavailable")
		}},
		{name: "wrong frontend scope", fetch: func(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
			if scope == domain.OnlineConfScopePosts {
				return domain.OnlineConfSnapshot{Scope: scope}, nil
			}
			return domain.OnlineConfSnapshot{Scope: domain.OnlineConfScopePosts}, nil
		}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if err := New(test.fetch).Refresh(context.Background()); err == nil {
				t.Fatal("Refresh() error = nil")
			}
		})
	}
}
