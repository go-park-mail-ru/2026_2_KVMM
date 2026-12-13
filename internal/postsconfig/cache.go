package postsconfig

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"kvmm/internal/domain"
)

const DefaultMaxTextLength = 256

type Values struct {
	MaxTextLength int  `json:"max_text_length"`
	LikesEnabled  bool `json:"likes_enabled"`
}

func flagEnabled(f domain.OnlineConfFlagSnapshot, userID int64, scope domain.OnlineConfScope, name string) bool {
	if slices.Contains(f.ExcludeIDs, userID) {
		return false
	}
	if slices.Contains(f.IncludeIDs, userID) {
		return true
	}
	bucket := domain.FeatureFlagBucket(userID, scope, name)
	return bucket < f.Rollout
}

type snapshot struct {
	maxTextLength int
	likes         *domain.OnlineConfFlagSnapshot
	posts         domain.OnlineConfSnapshot
	frontend      domain.OnlineConfSnapshot
}

type Cache struct {
	fetch   func(context.Context, domain.OnlineConfScope) (domain.OnlineConfSnapshot, error)
	current atomic.Pointer[snapshot]
}

func New(fetch func(context.Context, domain.OnlineConfScope) (domain.OnlineConfSnapshot, error)) *Cache {
	return &Cache{fetch: fetch}
}

func (c *Cache) Values(userID int64) Values {
	return c.current.Load().values(userID)
}

func (current *snapshot) values(userID int64) Values {
	if current == nil {
		return Values{MaxTextLength: DefaultMaxTextLength, LikesEnabled: true}
	}
	return Values{
		MaxTextLength: current.maxTextLength,
		LikesEnabled:  current.likes == nil || flagEnabled(*current.likes, userID, domain.OnlineConfScopePosts, "likes_enabled"),
	}
}

// Runtime возвращает настройки продукта и значения флагов для текущего пользователя.
func (c *Cache) Runtime(userID int64) map[string]any {
	current := c.current.Load()
	values := current.values(userID)
	result := map[string]any{"max_text_length": values.MaxTextLength, "likes_enabled": values.LikesEnabled}
	if current == nil {
		return result
	}
	for _, scope := range []domain.OnlineConfSnapshot{current.posts, current.frontend} {
		prefix := string(scope.Scope) + "."
		for name, value := range scope.Configs {
			result[prefix+name] = value
		}
		for name, flag := range scope.Flags {
			result[prefix+name] = flagEnabled(flag, userID, scope.Scope, name)
		}
	}
	return result
}

func (c *Cache) Refresh(ctx context.Context) error {
	data, err := c.fetch(ctx, domain.OnlineConfScopePosts)
	if err != nil {
		return fmt.Errorf("fetch posts snapshot: %w", err)
	}
	if data.Scope != domain.OnlineConfScopePosts {
		return fmt.Errorf("unexpected snapshot scope %q", data.Scope)
	}
	next := &snapshot{maxTextLength: DefaultMaxTextLength, posts: data}
	if raw, ok := data.Configs["max_text_length"]; ok {
		var limit int
		if err := json.Unmarshal(raw, &limit); err != nil || limit < 1 || limit > 2048 {
			return fmt.Errorf("invalid posts.max_text_length in snapshot")
		}
		next.maxTextLength = limit
	}
	if likes, ok := data.Flags["likes_enabled"]; ok {
		if likes.Rollout < 0 || likes.Rollout > 100 {
			return fmt.Errorf("invalid posts.likes_enabled in snapshot")
		}
		next.likes = &likes
	}
	frontend, err := c.fetch(ctx, domain.OnlineConfScopeFrontend)
	if err != nil {
		return fmt.Errorf("fetch frontend snapshot: %w", err)
	}
	if frontend.Scope != domain.OnlineConfScopeFrontend {
		return fmt.Errorf("unexpected frontend snapshot scope %q", frontend.Scope)
	}
	next.frontend = frontend
	c.current.Store(next)
	return nil
}

func (c *Cache) Poll(ctx context.Context, onError func(error)) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.Refresh(ctx); err != nil && ctx.Err() == nil {
				onError(err)
			}
		}
	}
}
