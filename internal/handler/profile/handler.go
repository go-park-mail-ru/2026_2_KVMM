package profile

import (
	"context"
	"kvmm/internal/domain"
	profileusecase "kvmm/internal/usecase/profile"
)

type ProfileHandler struct {
	useCase *profileusecase.UseCase
	search  interface {
		IndexProfile(context.Context, domain.Profile) error
	}
}

func NewProfileHandler(useCase *profileusecase.UseCase) *ProfileHandler {
	return &ProfileHandler{useCase: useCase}
}
func (h *ProfileHandler) SetSearchClient(s interface {
	IndexProfile(context.Context, domain.Profile) error
}) {
	h.search = s
}

// indexCurrentProfile обновляет публичный документ текущего пользователя в поисковом индексе.
func (h *ProfileHandler) indexCurrentProfile(ctx context.Context, session string) error {
	if h.search == nil {
		return nil
	}
	profile, err := h.useCase.Current(ctx, session)
	if err != nil {
		return err
	}
	return h.search.IndexProfile(ctx, profile)
}
