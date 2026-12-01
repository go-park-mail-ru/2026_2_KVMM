package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"golang.org/x/crypto/bcrypt"

	"kvmm/internal/domain"
	authmock "kvmm/internal/mocks/auth"
	"kvmm/internal/repository"
)

func TestRegisterLoginCurrentAndLogout(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := authmock.NewMockprofileRepository(ctrl)
	sessions := authmock.NewMocksessionRepository(ctrl)
	useCase := New(profiles, sessions)
	profile := domain.Profile{ID: 1, Nickname: "alice"}

	profiles.EXPECT().ReadByLoginAuth(gomock.Any(), "alice").Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	profiles.EXPECT().Create(gomock.Any(), gomock.Any()).Return(profile, nil)
	sessions.EXPECT().Create(int64(1)).Return("session", "csrf", nil)
	response, token, err := useCase.Register(context.Background(), domain.RegisterRequest{Nickname: "alice", Password: "password1"})
	if err != nil || response.Profile.ID != 1 || token != "session" {
		t.Fatalf("Register() = %+v, %q, %v", response, token, err)
	}

	hash, _ := bcrypt.GenerateFromPassword([]byte("password1"), bcrypt.MinCost)
	profiles.EXPECT().ReadByLoginAuth(gomock.Any(), "alice").Return(repository.AuthProfile{Profile: profile, PasswordHash: string(hash)}, nil)
	sessions.EXPECT().Create(int64(1)).Return("session", "csrf", nil)
	if _, token, err := useCase.Login(context.Background(), domain.LoginRequest{Login: "alice", Password: "password1"}); err != nil || token != "session" {
		t.Fatalf("Login() = %q, %v", token, err)
	}

	sessions.EXPECT().Read("session").Return(int64(1), "csrf", nil)
	profiles.EXPECT().ReadByID(gomock.Any(), int64(1)).Return(profile, nil)
	if me, err := useCase.Current(context.Background(), "session"); err != nil || me.Profile.ID != 1 {
		t.Fatalf("Current() = %+v, %v", me, err)
	}
	sessions.EXPECT().Read("session").Return(int64(1), "csrf", nil)
	sessions.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	sessions.EXPECT().Delete("session")
	if err := useCase.Logout("session", "csrf"); err != nil {
		t.Fatalf("Logout() error = %v", err)
	}
}

func TestAuthErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := authmock.NewMockprofileRepository(ctrl)
	sessions := authmock.NewMocksessionRepository(ctrl)
	useCase := New(profiles, sessions)

	profiles.EXPECT().ReadByLoginAuth(gomock.Any(), "alice").Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	if _, _, err := useCase.Login(context.Background(), domain.LoginRequest{Login: "alice", Password: "password1"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login(missing) error = %v", err)
	}
	profiles.EXPECT().ReadByLoginAuth(gomock.Any(), "alice").Return(repository.AuthProfile{}, errors.New("database unavailable"))
	if _, _, err := useCase.Register(context.Background(), domain.RegisterRequest{Nickname: "alice", Password: "password1"}); err == nil {
		t.Fatal("Register() expected repository error")
	}
	sessions.EXPECT().Read("missing").Return(int64(0), "", repository.ErrSessionNotFound)
	if _, err := useCase.Current(context.Background(), "missing"); err == nil {
		t.Fatal("Current() expected session error")
	}
}

func TestEmailAuthenticationFlows(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := authmock.NewMockprofileRepository(ctrl)
	sessions := authmock.NewMocksessionRepository(ctrl)
	sender := authmock.NewMockemailSender(ctrl)
	useCase := New(profiles, sessions, sender)
	ctx := context.Background()
	profile := domain.Profile{ID: 7, Nickname: "alice"}

	profiles.EXPECT().ReadByLoginAuth(ctx, "alice@example.com").Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	sender.EXPECT().SendAuthCode("alice@example.com", gomock.Any()).DoAndReturn(func(_ string, code string) error {
		if len(code) != 6 {
			t.Fatalf("code = %q", code)
		}
		return nil
	})
	if err := useCase.RequestRegisterEmailCode(ctx, " Alice@Example.com "); err != nil {
		t.Fatalf("RequestRegisterEmailCode() error = %v", err)
	}

	profiles.EXPECT().ReadByLoginAuth(ctx, "taken@example.com").Return(repository.AuthProfile{Profile: profile}, nil)
	sender.EXPECT().ReserveAuthCode("taken@example.com").Return(true)
	if err := useCase.RequestRegisterEmailCode(ctx, "taken@example.com"); err != nil {
		t.Fatalf("RequestRegisterEmailCode(taken) error = %v", err)
	}

	useCase.codes[emailCodeKey("new@example.com", registerEmailPurpose, 0)] = emailCode{code: "123456", expiresAt: time.Now().Add(time.Minute)}
	profiles.EXPECT().ReadByLoginAuth(ctx, "newnew").Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	profiles.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, params repository.CreateProfileParams) (domain.Profile, error) {
		if params.Email == nil || *params.Email != "new@example.com" || params.Nickname != "newnew" {
			t.Fatalf("Create params = %+v", params)
		}
		return profile, nil
	})
	sessions.EXPECT().Create(int64(7)).Return("session", "csrf", nil)
	if response, token, err := useCase.RegisterByEmail(ctx, domain.RegisterByEmailRequest{Email: "new@example.com", Code: "123456"}); err != nil || token != "session" || response.Profile.ID != 7 {
		t.Fatalf("RegisterByEmail() = %+v, %q, %v", response, token, err)
	}

	useCase.codes[emailCodeKey("alice@example.com", loginEmailPurpose, 7)] = emailCode{code: "111111", expiresAt: time.Now().Add(time.Minute)}
	profiles.EXPECT().ReadByLoginAuth(ctx, "alice@example.com").Return(repository.AuthProfile{Profile: profile}, nil)
	sessions.EXPECT().Create(int64(7)).Return("session", "csrf", nil)
	if _, _, err := useCase.LoginByEmail(ctx, domain.LoginByEmailRequest{Email: "alice@example.com", Code: "111111"}); err != nil {
		t.Fatalf("LoginByEmail() error = %v", err)
	}
}

func TestEmailChangeAndHelpers(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := authmock.NewMockprofileRepository(ctrl)
	sessions := authmock.NewMocksessionRepository(ctrl)
	sender := authmock.NewMockemailSender(ctrl)
	useCase := New(profiles, sessions, sender)
	ctx := context.Background()

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(2)
	sessions.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(2)
	profiles.EXPECT().ReadByLoginAuth(ctx, "new@example.com").Return(repository.AuthProfile{}, repository.ErrProfileNotFound)
	sender.EXPECT().SendAuthCode("new@example.com", gomock.Any()).Return(nil)
	if err := useCase.RequestEmailChange(ctx, "session", "csrf", "NEW@example.com"); err != nil {
		t.Fatalf("RequestEmailChange() error = %v", err)
	}
	useCase.codes[emailCodeKey("new@example.com", changeEmailPurpose, 7)] = emailCode{code: "222222", expiresAt: time.Now().Add(time.Minute)}
	profiles.EXPECT().Update(ctx, int64(7), gomock.Any()).Return(domain.Profile{ID: 7}, nil)
	if profile, err := useCase.ConfirmEmailChange(ctx, "session", "csrf", domain.ConfirmEmailRequest{Email: "new@example.com", Code: "222222"}); err != nil || profile.ID != 7 {
		t.Fatalf("ConfirmEmailChange() = %+v, %v", profile, err)
	}
	if code, err := numericCode(); err != nil || len(code) != 6 {
		t.Fatalf("numericCode() = %q, %v", code, err)
	}
	if password, err := randomPassword(); err != nil || len(password) != generatedPasswordLen {
		t.Fatalf("randomPassword() length = %d, %v", len(password), err)
	}
	if email := normalizeEmail(" Alice@EXAMPLE.com "); email != "alice@example.com" {
		t.Fatalf("normalizeEmail() = %q", email)
	}
	if key := emailCodeKey("A@E.COM", "login", 7); key != "login:a@e.com:7" {
		t.Fatalf("emailCodeKey() = %q", key)
	}
}
