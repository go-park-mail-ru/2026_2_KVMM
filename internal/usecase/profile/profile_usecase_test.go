package profile

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	profilemock "kvmm/internal/mocks/profile"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"
)

type profileRepositoryWithPopular struct {
	*profilemock.MockprofileRepository
	*profilemock.MockpopularProfilesRepository
}

func TestProfileUseCase(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(profiles, avatars, sessionusecase.New(session))
	ctx := context.Background()

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(4)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	profiles.EXPECT().Update(ctx, int64(7), gomock.Any()).Return(domain.Profile{ID: 7}, nil)
	avatars.EXPECT().Create(ctx, int64(7), gomock.Any()).Return(domain.Avatar{ID: 1}, nil)
	avatars.EXPECT().List(ctx, int64(7)).Return(domain.AvatarsResponse{Avatars: []domain.Avatar{{ID: 1}}}, nil)
	avatars.EXPECT().Delete(ctx, int64(7), int64(1)).Return(nil)

	name := "Alice"
	if _, err := useCase.Update(ctx, "session", "csrf", domain.UpdateProfileRequest{ProfileName: &name}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if _, err := useCase.UploadAvatar(ctx, "session", "csrf", domain.UploadAvatarRequest{Data: []byte("image")}); err != nil {
		t.Fatalf("UploadAvatar() error = %v", err)
	}
	if _, err := useCase.ListAvatars(ctx, "session"); err != nil {
		t.Fatalf("ListAvatars() error = %v", err)
	}
	if err := useCase.DeleteAvatar(ctx, "session", "csrf", 1); err != nil {
		t.Fatalf("DeleteAvatar() error = %v", err)
	}
}

func TestProfileUseCaseErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(profiles, avatars, sessionusecase.New(session))
	ctx := context.Background()

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	badBirthday := "not-a-date"
	if _, err := useCase.Update(ctx, "session", "csrf", domain.UpdateProfileRequest{Birthday: &badBirthday}); err == nil {
		t.Fatal("Update() expected birthday error")
	}
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	profiles.EXPECT().Update(ctx, int64(7), gomock.Any()).Return(domain.Profile{}, repository.ErrProfileConflict)
	if _, err := useCase.Update(ctx, "session", "csrf", domain.UpdateProfileRequest{}); !errors.Is(err, repository.ErrProfileConflict) {
		t.Fatalf("Update(conflict) error = %v", err)
	}
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	avatars.EXPECT().Create(ctx, int64(7), gomock.Any()).Return(domain.Avatar{}, repository.ErrAvatarLimit)
	if _, err := useCase.UploadAvatar(ctx, "session", "csrf", domain.UploadAvatarRequest{}); !errors.Is(err, repository.ErrAvatarLimit) {
		t.Fatalf("UploadAvatar(limit) error = %v", err)
	}
}

func TestProfileUseCaseReadInterestsAndPopular(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	popular := profilemock.NewMockpopularProfilesRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	interests := profilemock.NewMockinterestRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(profileRepositoryWithPopular{profiles, popular}, avatars, sessionusecase.New(session), interests)
	ctx := context.Background()
	uid := "550e8400-e29b-41d4-a716-446655440000"
	avatarURL := "/api/media/avatars/alice.png"

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(3)
	profiles.EXPECT().ProjectPublicProfile(ctx, gomock.Any(), int64(7), "").DoAndReturn(func(_ context.Context, p domain.Profile, _ int64, _ string) (domain.Profile, error) { return p, nil }).Times(2)
	profiles.EXPECT().ReadByLogin(ctx, "alice").Return(domain.Profile{ID: 1, Nickname: "alice"}, nil)
	profiles.EXPECT().SearchByUUID(ctx, uid).Return(domain.Profile{ID: 2, UID: uid, Nickname: "alice"}, nil)
	profiles.EXPECT().ReadByID(ctx, int64(7)).Return(domain.Profile{ID: 7, Nickname: "me"}, nil)
	avatars.EXPECT().List(ctx, int64(1)).Return(domain.AvatarsResponse{Avatars: []domain.Avatar{{URL: avatarURL}}}, nil)
	avatars.EXPECT().List(ctx, int64(2)).Return(domain.AvatarsResponse{}, nil)
	avatars.EXPECT().List(ctx, int64(7)).Return(domain.AvatarsResponse{}, nil)
	if profile, err := useCase.Find(ctx, "session", " alice "); err != nil || len(profile.AvatarURLs) != 1 {
		t.Fatalf("Find() = %+v, %v", profile, err)
	}
	if profile, err := useCase.FindByUUID(ctx, "session", uid); err != nil || profile.UID != uid {
		t.Fatalf("FindByUUID() = %+v, %v", profile, err)
	}
	if profile, err := useCase.Current(ctx, "session"); err != nil || profile.ID != 7 {
		t.Fatalf("Current() = %+v, %v", profile, err)
	}

	interests.EXPECT().ListVisible(ctx, uid, int64(0), "").Return(domain.ProfileInterestsResponse{ProfileUID: uid, Interests: []domain.Interest{{Name: "Go"}}}, nil)
	if response, err := useCase.Interests(ctx, " "+uid+" "); err != nil || len(response.Interests) != 1 {
		t.Fatalf("Interests() = %+v, %v", response, err)
	}
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(2)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(2)
	interests.EXPECT().Create(ctx, int64(7), "Go").Return(domain.Interest{Name: "Go"}, nil)
	interests.EXPECT().Delete(ctx, int64(7), uid).Return(nil)
	if _, err := useCase.AddInterest(ctx, "session", "csrf", " Go "); err != nil {
		t.Fatalf("AddInterest() error = %v", err)
	}
	if err := useCase.DeleteInterest(ctx, "session", "csrf", " "+uid+" "); err != nil {
		t.Fatalf("DeleteInterest() error = %v", err)
	}

	popular.EXPECT().ListPopular(ctx, uid, 5).Return([]domain.Profile{{ID: 1, UID: uid, Nickname: "alice", AvatarURLs: []string{avatarURL}}}, "next-profile", true, nil)
	response, err := useCase.Popular(ctx, uid, 5)
	if err != nil || !response.HasMore || response.Cursor != uid || response.NextCursor != "next-profile" || len(response.Profiles) != 1 || response.Profiles[0].AvatarURL == nil {
		t.Fatalf("Popular() = %+v, %v", response, err)
	}
}

func TestProfileUseCaseInterestValidation(t *testing.T) {
	ctrl := gomock.NewController(t)
	session := sessionmock.NewMockSessionReader(ctrl)
	interests := profilemock.NewMockinterestRepository(ctrl)
	useCase := New(profilemock.NewMockprofileRepository(ctrl), profilemock.NewMockavatarRepository(ctrl), sessionusecase.New(session), interests)
	interests.EXPECT().ListVisible(gomock.Any(), "uid", int64(0), "").Return(domain.ProfileInterestsResponse{}, nil)
	if _, err := useCase.Interests(context.Background(), "uid"); err != nil {
		t.Fatalf("Interests() error = %v", err)
	}
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	if _, err := useCase.AddInterest(context.Background(), "session", "csrf", strings.Repeat("x", 65)); !errors.Is(err, ErrInvalidInterest) {
		t.Fatalf("AddInterest() error = %v", err)
	}
}
