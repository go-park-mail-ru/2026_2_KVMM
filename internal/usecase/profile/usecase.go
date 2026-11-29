package profile

import (
	"context"
	"errors"
	"strings"
	"time"

	"kvmm/internal/domain"
	"kvmm/internal/logging"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUnauthorized       = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF        = sessionusecase.ErrInvalidCSRF
	ErrProfileNotFound    = repository.ErrProfileNotFound
	ErrConflict           = repository.ErrProfileConflict
	ErrEmailConfirm       = errors.New("email change requires confirmation")
	ErrAvatarLimit        = repository.ErrAvatarLimit
	ErrAvatarNotFound     = repository.ErrAvatarNotFound
	ErrInvalidAvatar      = repository.ErrInvalidAvatar
	ErrPopularUnavailable = errors.New("popular profiles repository unavailable")
)

type profileRepository interface {
	ReadByID(context.Context, int64) (domain.Profile, error)
	SearchByUUID(context.Context, string) (domain.Profile, error)
	ReadByLogin(context.Context, string) (domain.Profile, error)
	Update(context.Context, int64, repository.UpdateProfileParams) (domain.Profile, error)
}

type avatarRepository interface {
	Create(context.Context, int64, domain.UploadAvatarRequest) (domain.Avatar, error)
	List(context.Context, int64) (domain.AvatarsResponse, error)
	Delete(context.Context, int64, int64) error
	DeleteByUID(context.Context, int64, string) error
}

type popularProfilesRepository interface {
	ListPopular(context.Context, int, int) ([]domain.Profile, bool, error)
}

// UseCase содержит бизнес-логику изменения профиля
type UseCase struct {
	profiles profileRepository
	avatars  avatarRepository
	sessions *sessionusecase.UseCase
}

// New создаёт usecase профиля
func New(
	profiles profileRepository,
	avatars avatarRepository,
	sessions *sessionusecase.UseCase,
) *UseCase {
	return &UseCase{profiles: profiles, avatars: avatars, sessions: sessions}
}

// Find возвращает публичный профиль пользователя по логину, email или телефону.
func (u *UseCase) Find(
	ctx context.Context,
	sessionToken string,
	login string,
) (domain.Profile, error) {
	if _, _, err := u.sessions.Read(sessionToken); err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.ReadByLogin(ctx, strings.TrimSpace(login))
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "search profile", err)
		return domain.Profile{}, err
	}
	return u.attachAvatars(ctx, profile)
}

// SearchByID возвращает публичный профиль пользователя по ID
func (u *UseCase) SearchByID(
	ctx context.Context,
	sessionToken string,
	id int64,
) (domain.Profile, error) {
	if _, _, err := u.sessions.Read(sessionToken); err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.ReadByID(ctx, id)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "search profile by id", err)
		return domain.Profile{}, err
	}
	return u.attachAvatars(ctx, profile)
}

// FindByUUID возвращает публичный профиль пользователя по UUID.
func (u *UseCase) FindByUUID(
	ctx context.Context,
	sessionToken string,
	uuid string,
) (domain.Profile, error) {
	if _, _, err := u.sessions.Read(sessionToken); err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.SearchByUUID(ctx, strings.TrimSpace(uuid))
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "search profile by uuid", err)
		return domain.Profile{}, err
	}
	return u.attachAvatars(ctx, profile)
}

// Current возвращает текущий профиль с актуальным списком аватарок.
func (u *UseCase) Current(ctx context.Context, sessionToken string) (domain.Profile, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.ReadByID(ctx, userID)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "read current profile", err)
		return domain.Profile{}, err
	}
	return u.attachAvatars(ctx, profile)
}

// Popular возвращает страницу наиболее популярных пользователей.
func (u *UseCase) Popular(ctx context.Context, offset, limit int) (domain.PopularProfilesResponse, error) {
	repository, ok := u.profiles.(popularProfilesRepository)
	if !ok {
		return domain.PopularProfilesResponse{}, ErrPopularUnavailable
	}
	profiles, hasMore, err := repository.ListPopular(ctx, offset, limit)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "list popular", err)
		return domain.PopularProfilesResponse{}, err
	}
	items := make([]domain.ShortProfile, 0, len(profiles))
	for _, profile := range profiles {
		var avatarURL *string
		if len(profile.AvatarURLs) > 0 && profile.AvatarURLs[0] != "" {
			avatarURL = &profile.AvatarURLs[0]
		}
		items = append(items, domain.ShortProfile{
			ID: profile.ID, UID: profile.UID, Nickname: profile.Nickname,
			ProfileName: profile.ProfileName, Surname: profile.Surname,
			Patronymic: profile.Patronymic, AvatarURL: avatarURL,
		})
	}
	return domain.PopularProfilesResponse{Profiles: items, Offset: offset, Limit: limit, HasMore: hasMore}, nil
}

// attachAvatars добавляет к публичному профилю его активные аватарки
func (u *UseCase) attachAvatars(ctx context.Context, profile domain.Profile) (domain.Profile, error) {
	avatars, err := u.avatars.List(ctx, profile.ID)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "load profile avatars", err)
		return domain.Profile{}, err
	}

	profile.AvatarURLs = make([]string, 0, len(avatars.Avatars))
	for _, avatar := range avatars.Avatars {
		profile.AvatarURLs = append(profile.AvatarURLs, avatar.URL)
	}
	return profile, nil
}

// Update проверяет сессию, хеширует новый пароль и изменяет переданные поля
func (u *UseCase) Update(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.UpdateProfileRequest,
) (domain.Profile, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Profile{}, err
	}
	if req.Email != nil {
		return domain.Profile{}, ErrEmailConfirm
	}

	params := repository.UpdateProfileParams{
		Nickname:    req.Nickname,
		PhoneNumber: req.PhoneNumber,
		ProfileName: req.ProfileName,
		Surname:     req.Surname,
		Patronymic:  req.Patronymic,
		Gender:      req.Gender,
		Bio:         req.Bio,
		City:        req.City,
		Education:   req.Education,
		Workplace:   req.Workplace,
	}

	if req.Birthday != nil {
		value := strings.TrimSpace(*req.Birthday)
		if value != "" {
			birthday, parseErr := time.Parse("2006-01-02", value)
			if parseErr != nil {
				return domain.Profile{}, parseErr
			}
			params.Birthday = &birthday
		}
	}

	if req.Password != nil {
		hash, hashErr := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if hashErr != nil {
			logging.LogUseCaseErrorContext(ctx, "profile", "hash password", hashErr)
			return domain.Profile{}, hashErr
		}
		hashString := string(hash)
		params.PasswordHash = &hashString
	}

	profile, err := u.profiles.Update(ctx, userID, params)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "update profile", err)
	}
	return profile, err
}

// UploadAvatar загружает новую аватарку текущего пользователя
func (u *UseCase) UploadAvatar(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	req domain.UploadAvatarRequest,
) (domain.Avatar, error) {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Avatar{}, err
	}
	avatar, err := u.avatars.Create(ctx, userID, req)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "create avatar", err)
	}
	return avatar, err
}

// ListAvatars возвращает аватарки текущего пользователя от новой к старой
func (u *UseCase) ListAvatars(ctx context.Context, sessionToken string) (domain.AvatarsResponse, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.AvatarsResponse{}, err
	}
	response, err := u.avatars.List(ctx, userID)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "list avatars", err)
	}
	return response, err
}

// DeleteAvatar удаляет выбранную аватарку текущего пользователя
func (u *UseCase) DeleteAvatar(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	avatarID int64,
) error {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return err
	}
	err = u.avatars.Delete(ctx, userID, avatarID)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "delete avatar", err)
	}
	return err
}

// DeleteAvatarByUID удаляет аватарку текущего пользователя по UUID
func (u *UseCase) DeleteAvatarByUID(
	ctx context.Context,
	sessionToken string,
	csrfToken string,
	avatarUID string,
) error {
	userID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return err
	}
	err = u.avatars.DeleteByUID(ctx, userID, avatarUID)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "profile", "delete avatar", err)
	}
	return err
}
