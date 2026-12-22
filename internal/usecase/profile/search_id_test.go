package profile

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	profilemock "kvmm/internal/mocks/profile"
	sessionmock "kvmm/internal/mocks/session"
	sessionusecase "kvmm/internal/usecase/session"
)

func TestSearchProfileByID(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	sessions := sessionmock.NewMockSessionReader(ctrl)
	u := New(profiles, avatars, sessionusecase.New(sessions))
	ctx := context.Background()
	sessions.EXPECT().Read("s").Return(int64(7), "csrf", nil).Times(3)
	profiles.EXPECT().ReadByID(ctx, int64(9)).Return(domain.Profile{ID: 9, Nickname: "alice"}, nil)
	avatars.EXPECT().List(ctx, int64(9)).Return(domain.AvatarsResponse{Avatars: []domain.Avatar{{URL: "/avatar.png"}}}, nil)
	profiles.EXPECT().ProjectPublicProfile(ctx, gomock.Any(), int64(7), "").DoAndReturn(func(_ context.Context, p domain.Profile, _ int64, _ string) (domain.Profile, error) { return p, nil })
	got, err := u.SearchByID(ctx, "s", 9)
	if err != nil || len(got.AvatarURLs) != 1 || got.AvatarURLs[0] != "/avatar.png" {
		t.Fatalf("profile=%+v err=%v", got, err)
	}
	profiles.EXPECT().ReadByID(ctx, int64(10)).Return(domain.Profile{}, ErrProfileNotFound)
	if _, err = u.SearchByID(ctx, "s", 10); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("missing=%v", err)
	}
	profiles.EXPECT().ReadByID(ctx, int64(9)).Return(domain.Profile{ID: 9}, nil)
	avatars.EXPECT().List(ctx, int64(9)).Return(domain.AvatarsResponse{}, errors.New("avatar storage"))
	if _, err = u.SearchByID(ctx, "s", 9); err == nil {
		t.Fatal("avatar failure ignored")
	}
	if _, err = u.SearchByID(ctx, "", 9); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("auth=%v", err)
	}
}
