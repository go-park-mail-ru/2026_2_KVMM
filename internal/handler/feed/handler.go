package feed

import (
	"context"
	"kvmm/internal/domain"
	feedusecase "kvmm/internal/usecase/feed"
)

type presentationReader interface {
	PresentationPage(context.Context, string, string, int, int64) (domain.PresentationPage, error)
}

func (h *FeedHandler) WithPresentation(enabled func(int64) bool, reader presentationReader) *FeedHandler {
	h.enabled = enabled
	h.presentation = reader
	return h
}

type FeedHandler struct {
	enabled      func(int64) bool
	presentation presentationReader
	useCase      *feedusecase.UseCase
}

// NewFeedHandler создаёт обработчик запросов ленты
func NewFeedHandler(useCase *feedusecase.UseCase) *FeedHandler {
	return &FeedHandler{useCase: useCase}
}
