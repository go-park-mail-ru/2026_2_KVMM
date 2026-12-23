package domain

import "context"

// PrivacyViewer задаёт зрителя и режим предпросмотра публичных данных.
type PrivacyViewer struct {
	ID      int64
	Preview string
}
type privacyViewerKey struct{}

// WithPrivacyViewer передаёт зрителя в репозитории и клиенты сервисов.
func WithPrivacyViewer(ctx context.Context, viewer PrivacyViewer) context.Context {
	return context.WithValue(ctx, privacyViewerKey{}, viewer)
}

// PrivacyViewerFromContext отличает публичный запрос гостя от внутреннего вызова.
func PrivacyViewerFromContext(ctx context.Context) (PrivacyViewer, bool) {
	viewer, ok := ctx.Value(privacyViewerKey{}).(PrivacyViewer)
	return viewer, ok
}
