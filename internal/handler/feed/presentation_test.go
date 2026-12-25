package feed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"
	"kvmm/internal/domain"
	feedmock "kvmm/internal/mocks/feed"
	feedusecase "kvmm/internal/usecase/feed"
)

type screenStub struct{ calls int }

func (s *screenStub) PresentationPage(_ context.Context, status, cursor string, limit int, id int64) (domain.PresentationPage, error) {
	s.calls++
	return domain.PresentationPage{Session: "screen"}, nil
}

func TestScreenIsolation(t *testing.T) {
	ordinary := feedmock.NewMockpostRepository(gomock.NewController(t))
	ordinary.EXPECT().ReadFeedPostsByUUID(gomock.Any(), "", 10).Return([]domain.Post{{UID: "ordinary"}}, "", false, nil).Times(1)
	screen := &screenStub{}
	h := NewFeedHandler(feedusecase.New(ordinary)).WithPresentation(func(id int64) bool { return id == 17 }, screen)
	for _, tc := range []struct {
		id    int64
		query string
		code  int
	}{
		{17, "", 200}, {18, "", 200}, {18, "?presentation=1", 403}, {0, "", 503},
	} {
		r := httptest.NewRequest(http.MethodGet, "/api/feed"+tc.query, nil)
		r.AddCookie(&http.Cookie{Name: "session_id", Value: "test"})
		w := httptest.NewRecorder()
		h.List(w, r.WithContext(domain.WithPrivacyViewer(r.Context(), domain.PrivacyViewer{ID: tc.id})))
		if w.Code != tc.code {
			t.Errorf("viewer %d query %q returned %d", tc.id, tc.query, w.Code)
		}
	}
	if screen.calls != 1 {
		t.Fatalf("presentation queries: %d", screen.calls)
	}
}
