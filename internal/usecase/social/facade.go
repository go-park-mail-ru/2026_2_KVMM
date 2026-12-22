package social

import (
	"context"
	"errors"
	"kvmm/internal/domain"
)

// Input описывает действие пользователя в настройках и знакомствах.
type Input = input

// Snapshot сохраняет конфигурацию на время одного запроса.
type Snapshot struct{ options *options }

func (s *Service) Snapshot() *Snapshot {
	o := s.conf.Load()
	if o == nil {
		return nil
	}
	return &Snapshot{options: o}
}
func (o *Snapshot) Flag(id int64, name string) bool                   { return o.options.flag(id, name) }
func (s *Service) Note(ctx context.Context, id int64, in Input) error { return s.note(ctx, id, in) }
func (s *Service) Safety(ctx context.Context, id int64, o *Snapshot, in Input) error {
	return s.safety(ctx, id, o.options, in)
}
func (s *Service) Act(ctx context.Context, id int64, o *Snapshot, in Input) error {
	return s.act(ctx, id, o.options, in)
}
func (s *Service) Weekly(ctx context.Context, id int64, o *Snapshot, mid string) (map[string]any, error) {
	return s.weekly(ctx, id, o.options, mid)
}
func (s *Service) Save(ctx context.Context, id int64, o *Snapshot, key string, changes map[string]any) error {
	return s.save(ctx, id, o.options, key, changes)
}
func (s *Service) Settings(ctx context.Context, id int64, o *Snapshot) (map[string]any, error) {
	return s.settings(ctx, id, o.options)
}

// ProblemDetails предоставляет обработчику код и сообщение ошибки сценария.
func ProblemDetails(err error) (domain.SocialErrorKind, string, bool) {
	var p problem
	if errors.As(err, &p) {
		return p.Kind, p.Message, true
	}
	return "", "", false
}
