// Package social extends the user service with account preferences and weekly introductions.
package social

import (
	"context"
	"go.uber.org/zap"
	"kvmm/internal/domain"
	"kvmm/internal/postsconfig"
	"strings"
	"sync/atomic"
	"time"
	_ "time/tzdata"
)

type messageRepository interface {
	SavePost(context.Context, int64, string) (bool, error)
	Edit(context.Context, int64, string, string, string) (domain.SocialMessageChange, error)
	Delete(context.Context, int64, string, string) (domain.SocialMessageChange, error)
}

type flagReader interface {
	Snapshot(context.Context, domain.OnlineConfScope) (domain.OnlineConfSnapshot, error)
}

type Service struct {
	db             domain.SocialRepository
	flags          flagReader
	messages       messageRepository
	conf           atomic.Pointer[options]
	messageEdited  func(int64, string, string, string, time.Time)
	messageDeleted func(int64, string, string, time.Time)
}

type options struct {
	flags  domain.OnlineConfSnapshot
	values map[string]int
}

var defaults = map[string]int{
	"duration_days":             7,
	"offer_ttl_hours":           24,
	"max_offers_per_week":       3,
	"rematch_cooldown_hours":    12,
	"repeat_pair_cooldown_days": 90,
	"final_question_count":      10,
	"final_completion_hours":    72,
	"correct_answer_xp":         5,
	"daily_challenge_xp":        10,
	"final_completion_xp":       30,
}

func (o *options) flag(id int64, name string) bool {
	f, ok := o.flags.Flags[name]
	return ok && postsconfig.FlagEnabled(f, id, domain.OnlineConfScopeFrontend, name)
}
func (o *options) pair(a, b int64, name string) bool { return o.flag(a, name) && o.flag(b, name) }
func (s *Service) refresh(ctx context.Context) error {
	flags, err := s.flags.Snapshot(ctx, domain.OnlineConfScopeFrontend)
	if err != nil {
		return err
	}
	o := &options{flags: flags, values: map[string]int{}}
	for key, value := range defaults {
		o.values[key] = value
	}
	s.conf.Store(o)
	return nil
}

// SetMessageDeletedNotifier подключает уведомление об удалении сообщения.
func (s *Service) SetMessageDeletedNotifier(notify func(int64, string, string, time.Time)) {
	s.messageDeleted = notify
}

// SetMessageEditedNotifier подключает уведомление об изменении сообщения.
func (s *Service) SetMessageEditedNotifier(notify func(int64, string, string, string, time.Time)) {
	s.messageEdited = notify
}

func New(db domain.SocialRepository, flags flagReader, messages messageRepository) *Service {
	return &Service{db: db, flags: flags, messages: messages}
}
func (s *Service) Run(ctx context.Context, log *zap.Logger) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		if err := s.refresh(ctx); err != nil {
			log.Warn("social configuration unavailable")
		} else if err := s.tick(ctx); err != nil {
			log.Warn("weekly scheduler failed", zap.Error(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

type problem = domain.SocialError

type input = domain.SocialAction

var forbidden = problem{Kind: domain.SocialForbidden, Message: "Действие недоступно"}
var stale = problem{Kind: domain.SocialStale, Message: "Состояние изменилось. Обновите страницу."}
var invalid = problem{Kind: domain.SocialInvalid, Message: "Проверьте введённые данные"}

var ErrInvalid error = invalid
var ErrForbidden error = forbidden

type section struct {
	fields map[string]string
}

var sections = map[string]section{
	"general":       {map[string]string{"theme": "system light dark", "timezone": "tz", "seasonal_effects": "bool", "animations_enabled": "bool"}},
	"privacy":       {map[string]string{"profile_name": "all friends self", "surname": "all friends self", "patronymic": "all friends self", "gender": "all friends self", "age": "all friends self", "birthday": "all friends self", "bio": "all friends self", "city": "all friends self", "education": "all friends self", "workplace": "all friends self", "interests": "all friends self", "friends": "all friends self", "communities": "all friends self", "messages": "all friends nobody", "requests": "all friends nobody"}},
	"notifications": {map[string]string{"messages": "bool", "friend_requests": "bool", "likes": "bool", "comments": "bool", "reposts": "bool", "community": "bool", "matching": "bool", "reminders": "bool", "final": "bool"}},
	"matching":      {map[string]string{"enabled": "bool", "frequency": "weekly fortnight monthly manual", "mode": "similar mixed surprise", "goal": "friend interests talk", "pace": "daily slow often", "auto_rematch": "bool", "games_enabled": "bool", "paused": "bool", "skip_next": "bool", "use_interests": "bool"}},
}

func (s *Service) settings(ctx context.Context, id int64, o *options) (object, error) {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = tx.EnsureSettings(ctx, id); e != nil {
		return nil, e
	}
	out, e := tx.ReadSettings(ctx, id)
	if e != nil {
		return nil, e
	}
	if !o.flag(id, "settings") {
		delete(out, "catalog")
	}
	return out, tx.Commit(ctx)
}
func (s *Service) save(ctx context.Context, id int64, o *options, key string, changes object) error {
	spec, ok := sections[key]
	if !ok || len(changes) == 0 {
		return invalid
	}
	if !o.flag(id, "settings") {
		return forbidden
	}
	var updates []domain.SocialSettingUpdate
	for field, val := range changes {
		kind, ok := spec.fields[field]
		if !ok {
			return invalid
		}
		switch kind {
		case "bool":
			if _, ok := val.(bool); !ok {
				return invalid
			}
		case "tz":
			str, ok := val.(string)
			if !ok || len(str) > 64 || str == "" || str == "Local" {
				return invalid
			}
			if _, err := time.LoadLocation(str); err != nil {
				return invalid
			}
		default:
			str, ok := val.(string)
			if !ok || str == "" || strings.Contains(str, " ") || !strings.Contains(" "+kind+" ", " "+str+" ") {
				return invalid
			}
		}
		if field == "seasonal_effects" && !o.flag(id, "snow_enabled") {
			return forbidden
		}
		updates = append(updates, domain.SocialSettingUpdate{Name: field, Value: val})
	}
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = tx.EnsureSettings(ctx, id); e != nil {
		return e
	}
	clearRequested := false
	if key == "matching" {
		if changes["enabled"] == true {
			if err := checkAdult(ctx, tx, id); err != nil {
				return err
			}
		}
		if changes["enabled"] == false || changes["paused"] == true || changes["skip_next"] == true {
			if e = cancelOffer(ctx, tx, id, o); e != nil {
				return e
			}
			clearRequested = true
		}
	}
	if e = tx.UpdateSettings(ctx, id, key, updates, clearRequested); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
