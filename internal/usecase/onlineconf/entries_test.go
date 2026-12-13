package onlineconf

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	onlineconfmock "kvmm/internal/mocks/onlineconf"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"

	"golang.org/x/crypto/bcrypt"
)

func newAdminUseCase(t *testing.T) (*AdminUseCase, *onlineconfmock.MockentryRepository, *onlineconfmock.MockadminRepository, *onlineconfmock.MockprofileResolver, *sessionmock.MockSessionReader) {
	t.Helper()
	ctrl := gomock.NewController(t)
	entries := onlineconfmock.NewMockentryRepository(ctrl)
	admins := onlineconfmock.NewMockadminRepository(ctrl)
	profiles := onlineconfmock.NewMockprofileResolver(ctrl)
	sessions := sessionmock.NewMockSessionReader(ctrl)
	useCase := NewAdminUseCase(entries, admins, sessionusecase.New(sessions), profiles, ProfileIdentity{ID: 1, UID: "bootstrap", CreatedAt: time.Unix(1, 0)})
	return useCase, entries, admins, profiles, sessions
}

func adminRead(sessions *sessionmock.MockSessionReader, token string) {
	sessions.EXPECT().Read(token).Return(int64(1), "csrf", nil)
}

func adminWrite(sessions *sessionmock.MockSessionReader, token, csrf string) {
	adminRead(sessions, token)
	sessions.EXPECT().ValidateCSRF(token, csrf).Return(nil)
}

func TestAdminUseCaseCreateAndUpdateEntries(t *testing.T) {
	ctx := context.Background()
	useCase, entries, _, profiles, sessions := newAdminUseCase(t)
	value := json.RawMessage(`50`)
	adminWrite(sessions, "session", "csrf")
	entries.EXPECT().CreateEntry(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, params repository.CreateOnlineConfEntryParams) (domain.OnlineConfEntry, error) {
		if params.Scope != domain.OnlineConfScopePosts || params.Name != "max_text_length" || string(params.Value) != "50" || params.CreatedByProfileID != 1 {
			t.Fatalf("CreateEntry params = %+v", params)
		}
		return domain.OnlineConfEntry{UID: "entry", Kind: domain.OnlineConfEntryConfig}, nil
	})
	if _, err := useCase.CreateEntry(ctx, "session", "csrf", domain.CreateOnlineConfEntryRequest{Scope: domain.OnlineConfScopePosts, Name: " max_text_length ", Kind: domain.OnlineConfEntryConfig, Value: value}); err != nil {
		t.Fatalf("CreateEntry() error = %v", err)
	}

	rollout := 0
	include := []string{"user-uid"}
	adminWrite(sessions, "session", "csrf")
	entries.EXPECT().ReadEntry(ctx, "flag").Return(domain.OnlineConfEntry{UID: "flag", Scope: domain.OnlineConfScopePosts, Name: "likes_enabled", Kind: domain.OnlineConfEntryFlag, Rollout: &rollout}, nil)
	profiles.EXPECT().GetProfileIDByUID(ctx, "user-uid").Return(int64(9), nil)
	entries.EXPECT().UpdateEntry(ctx, "flag", gomock.Any()).DoAndReturn(func(_ context.Context, _ string, params repository.UpdateOnlineConfEntryParams) (domain.OnlineConfEntry, error) {
		if !params.ReplaceTargets || len(params.Targets) != 1 || params.Targets[0].Mode != domain.OnlineConfTargetInclude || params.Targets[0].ProfileID != 9 {
			t.Fatalf("UpdateEntry params = %+v", params)
		}
		return domain.OnlineConfEntry{UID: "flag"}, nil
	})
	if _, err := useCase.UpdateEntry(ctx, "session", "csrf", "flag", domain.UpdateOnlineConfEntryRequest{Include: &include}); err != nil {
		t.Fatalf("UpdateEntry() error = %v", err)
	}

	adminWrite(sessions, "session", "csrf")
	if _, err := useCase.CreateEntry(ctx, "session", "csrf", domain.CreateOnlineConfEntryRequest{Scope: domain.OnlineConfScopePosts, Name: "max_text_length", Kind: domain.OnlineConfEntryConfig, Value: json.RawMessage(`0`)}); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("CreateEntry(invalid product value) error = %v", err)
	}
}

func TestAdminUseCaseEvaluateFlagPrecedence(t *testing.T) {
	ctx := context.Background()
	useCase, entries, _, profiles, sessions := newAdminUseCase(t)
	rollout := 100
	entry := domain.OnlineConfEntry{Scope: domain.OnlineConfScopePosts, Name: "likes_enabled", Kind: domain.OnlineConfEntryFlag, Rollout: &rollout, Exclude: []string{"blocked"}}
	adminRead(sessions, "session")
	entries.EXPECT().ReadEntryByScopeName(ctx, domain.OnlineConfScopePosts, "likes_enabled").Return(entry, nil)
	profiles.EXPECT().GetProfileIDByUID(ctx, "blocked").Return(int64(9), nil)
	result, err := useCase.EvaluateFlag(ctx, "session", domain.OnlineConfScopePosts, "likes_enabled", "blocked")
	if err != nil || result.Enabled || result.Reason != "exclude" || result.Rollout != 100 {
		t.Fatalf("EvaluateFlag(exclude) = %+v, %v", result, err)
	}

	rollout = 0
	entry.Exclude = nil
	entry.Include = []string{"included"}
	entry.Rollout = &rollout
	adminRead(sessions, "session")
	entries.EXPECT().ReadEntryByScopeName(ctx, domain.OnlineConfScopePosts, "likes_enabled").Return(entry, nil)
	profiles.EXPECT().GetProfileIDByUID(ctx, "included").Return(int64(10), nil)
	result, err = useCase.EvaluateFlag(ctx, "session", domain.OnlineConfScopePosts, "likes_enabled", "included")
	if err != nil || !result.Enabled || result.Reason != "include" || result.Rollout != 0 {
		t.Fatalf("EvaluateFlag(include) = %+v, %v", result, err)
	}
}

func TestAdminUseCaseAccessAndAdministrators(t *testing.T) {
	ctx := context.Background()
	useCase, entries, admins, profiles, sessions := newAdminUseCase(t)
	adminRead(sessions, "session")
	entries.EXPECT().ListEntries(ctx, domain.OnlineConfScopePosts, "like").Return([]domain.OnlineConfEntry{{UID: "entry"}}, nil)
	if entries, err := useCase.ListEntries(ctx, "session", domain.OnlineConfScopePosts, "like"); err != nil || len(entries) != 1 {
		t.Fatalf("ListEntries() = %+v, %v", entries, err)
	}

	adminWrite(sessions, "session", "csrf")
	profiles.EXPECT().GetProfileIDByUID(ctx, "new-admin").Return(int64(3), nil)
	admins.EXPECT().CreateAdmin(ctx, gomock.Any()).Return(domain.OnlineConfAdmin{ProfileUID: "new-admin"}, nil)
	if _, err := useCase.GrantAdmin(ctx, "session", "csrf", domain.GrantOnlineConfAdminRequest{ProfileUID: "new-admin"}); err != nil {
		t.Fatalf("GrantAdmin() error = %v", err)
	}

	adminWrite(sessions, "session", "csrf")
	profiles.EXPECT().GetProfileIDByUID(ctx, "new-admin").Return(int64(3), nil)
	admins.EXPECT().DeleteAdmin(ctx, int64(3)).Return(nil)
	if err := useCase.RevokeAdmin(ctx, "session", "csrf", "new-admin"); err != nil {
		t.Fatalf("RevokeAdmin() error = %v", err)
	}

	if _, err := useCase.ListEntries(ctx, "", domain.OnlineConfScopePosts, ""); !errors.Is(err, sessionusecase.ErrUnauthorized) {
		t.Fatalf("ListEntries(unauthorized) error = %v", err)
	}
}

func TestAdminUseCaseSnapshotAndNonBootstrapAccess(t *testing.T) {
	ctx := context.Background()
	useCase, entries, admins, _, sessions := newAdminUseCase(t)
	sessions.EXPECT().Read("member").Return(int64(2), "csrf", nil).Times(2)
	admins.EXPECT().ReadAdminByProfileID(ctx, int64(2)).Return(domain.OnlineConfAdmin{ProfileUID: "member"}, nil).Times(2)
	admins.EXPECT().ListAdmins(ctx).Return([]domain.OnlineConfAdmin{{ProfileUID: "member"}}, nil)
	list, err := useCase.ListAdmins(ctx, "member")
	if err != nil || len(list) != 2 || !list[0].IsBootstrap || list[1].ProfileUID != "member" {
		t.Fatalf("ListAdmins() = %+v, %v", list, err)
	}
	if err := useCase.CheckAccess(ctx, "member"); err != nil {
		t.Fatalf("CheckAccess() error = %v", err)
	}

	entries.EXPECT().Snapshot(ctx, domain.OnlineConfScopePosts).Return(domain.OnlineConfSnapshot{Scope: domain.OnlineConfScopePosts}, nil)
	if snapshot, err := useCase.Snapshot(ctx, domain.OnlineConfScopePosts); err != nil || snapshot.Scope != domain.OnlineConfScopePosts {
		t.Fatalf("Snapshot() = %+v, %v", snapshot, err)
	}
	if _, err := useCase.Snapshot(ctx, "unknown"); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("Snapshot(invalid) error = %v", err)
	}
}

func TestAdminUseCaseValidationHelpers(t *testing.T) {
	rollout := 101
	if err := validateNewEntry(domain.CreateOnlineConfEntryRequest{Scope: domain.OnlineConfScopePosts, Name: "bad-name", Kind: domain.OnlineConfEntryFlag, Rollout: &rollout}); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("validateNewEntry(name) = %v", err)
	}
	if err := validateProductConfig(domain.OnlineConfScopePosts, "max_text_length", json.RawMessage(`2049`)); !errors.Is(err, ErrInvalidEntry) {
		t.Fatalf("validateProductConfig() = %v", err)
	}
	if !containsUID([]string{"a"}, "a") || containsUID([]string{"a"}, "b") || !isOnlineConfScope(domain.OnlineConfScopeFrontend) || isOnlineConfScope("unknown") {
		t.Fatal("OnlineConf helper result is incorrect")
	}
}

func TestBootstrapperCreatesAndReusesProfile(t *testing.T) {
	ctx := context.Background()
	login, password := "onlineconf_admin", "Password123"

	ctrl := gomock.NewController(t)
	profiles := onlineconfmock.NewMockprofileRepository(ctrl)
	bootstrapper := NewBootstrapper(profiles)
	profiles.EXPECT().ReadByLoginAuth(ctx, login).Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	profiles.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, params repository.CreateProfileParams) (domain.Profile, error) {
		if params.Nickname != login || bcrypt.CompareHashAndPassword([]byte(params.PasswordHash), []byte(password)) != nil {
			t.Fatalf("Create params = %+v", params)
		}
		return domain.Profile{ID: 7, UID: "profile", Nickname: login}, nil
	})
	result, err := bootstrapper.EnsureProfile(ctx, login, password)
	if err != nil || !result.Created || result.Profile.ID != 7 {
		t.Fatalf("EnsureProfile(create) = %+v, %v", result, err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	ctrl = gomock.NewController(t)
	profiles = onlineconfmock.NewMockprofileRepository(ctrl)
	bootstrapper = NewBootstrapper(profiles)
	profiles.EXPECT().ReadByLoginAuth(ctx, login).Return(repository.AuthProfile{Profile: domain.Profile{ID: 7, UID: "profile", Nickname: login}, PasswordHash: string(hash)}, nil)
	result, err = bootstrapper.EnsureProfile(ctx, " "+login+" ", password)
	if err != nil || result.Created || result.Profile.Nickname != login {
		t.Fatalf("EnsureProfile(existing) = %+v, %v", result, err)
	}

	ctrl = gomock.NewController(t)
	profiles = onlineconfmock.NewMockprofileRepository(ctrl)
	bootstrapper = NewBootstrapper(profiles)
	profiles.EXPECT().ReadByLoginAuth(ctx, login).Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	profiles.EXPECT().Create(ctx, gomock.Any()).Return(domain.Profile{}, repository.ErrProfileConflict)
	profiles.EXPECT().ReadByLoginAuth(ctx, login).Return(repository.AuthProfile{Profile: domain.Profile{ID: 8, UID: "concurrent", Nickname: login}, PasswordHash: string(hash)}, nil)
	result, err = bootstrapper.EnsureProfile(ctx, login, password)
	if err != nil || result.Created || result.Profile.ID != 8 {
		t.Fatalf("EnsureProfile(concurrent) = %+v, %v", result, err)
	}

	if _, err := bootstrapper.EnsureProfile(ctx, "bad login", password); err == nil {
		t.Fatal("EnsureProfile(invalid login) error = nil")
	}
	if _, err := bootstrapper.EnsureProfile(ctx, login, "short"); err == nil {
		t.Fatal("EnsureProfile(invalid password) error = nil")
	}
}

func TestAuthorizeStickerWrite(t *testing.T) {
	ctx := context.Background()
	u, _, admins, _, sessions := newAdminUseCase(t)
	sessions.EXPECT().Read("member").Return(int64(2), "csrf", nil)
	sessions.EXPECT().ValidateCSRF("member", "csrf").Return(nil)
	admins.EXPECT().ReadAdminByProfileID(ctx, int64(2)).Return(domain.OnlineConfAdmin{}, repository.ErrOnlineConfAdminNotFound)
	if err := u.AuthorizeStickerWrite(ctx, "member", "csrf"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-admin allowed: %v", err)
	}
	sessions.EXPECT().Read("admin").Return(int64(1), "csrf", nil)
	sessions.EXPECT().ValidateCSRF("admin", "bad").Return(errors.New("bad csrf"))
	if err := u.AuthorizeStickerWrite(ctx, "admin", "bad"); !errors.Is(err, sessionusecase.ErrInvalidCSRF) {
		t.Fatalf("bad csrf allowed: %v", err)
	}
	adminWrite(sessions, "session", "csrf")
	if err := u.AuthorizeStickerWrite(ctx, "session", "csrf"); err != nil {
		t.Fatalf("bootstrap denied: %v", err)
	}
}
