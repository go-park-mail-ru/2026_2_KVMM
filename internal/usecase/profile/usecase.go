package profile

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/report"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrUnauthorized         = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF          = sessionusecase.ErrInvalidCSRF
	ErrProfileNotFound      = domain.ErrProfileNotFound
	ErrConflict             = domain.ErrProfileConflict
	ErrEmailConfirm         = errors.New("email change requires confirmation")
	ErrAvatarLimit          = domain.ErrAvatarLimit
	ErrAvatarNotFound       = domain.ErrAvatarNotFound
	ErrInvalidAvatar        = domain.ErrInvalidAvatar
	ErrPopularUnavailable   = errors.New("popular profiles repository unavailable")
	ErrInterestsUnavailable = errors.New("profile interests repository unavailable")
	ErrInvalidInterest      = errors.New("interest must contain 1 to 64 characters")
	ErrInterestLimit        = domain.ErrInterestLimit
	ErrInterestNotFound     = domain.ErrInterestNotFound
	ErrInterestConflict     = domain.ErrInterestConflict
)

type profileRepository interface {
	profileStore
	ProjectPublicProfile(context.Context, domain.Profile, int64, string) (domain.Profile, error)
}

type profileStore interface {
	ReadByID(context.Context, int64) (domain.Profile, error)
	SearchByUUID(context.Context, string) (domain.Profile, error)
	ReadByLogin(context.Context, string) (domain.Profile, error)
	Update(context.Context, int64, domain.UpdateProfileParams) (domain.Profile, error)
}

type avatarRepository interface {
	Create(context.Context, int64, domain.UploadAvatarRequest) (domain.Avatar, error)
	List(context.Context, int64) (domain.AvatarsResponse, error)
	Delete(context.Context, int64, int64) error
	DeleteByUID(context.Context, int64, string) error
}

type popularProfilesRepository interface {
	ListPopular(context.Context, string, int) ([]domain.Profile, string, bool, error)
}

type interestRepository interface {
	ListVisible(context.Context, string, int64, string) (domain.ProfileInterestsResponse, error)
	Create(context.Context, int64, string) (domain.Interest, error)
	Delete(context.Context, int64, string) error
}

type searchIndex interface {
	IndexProfile(context.Context, domain.Profile) error
}

func (u *UseCase) SetSearchIndex(index searchIndex) { u.index = index }

// UseCase содержит бизнес-логику изменения профиля
type UseCase struct {
	index     searchIndex
	profiles  profileRepository
	avatars   avatarRepository
	sessions  *sessionusecase.UseCase
	interests interestRepository
}

// New создаёт usecase профиля
func New(
	profiles profileRepository,
	avatars avatarRepository,
	sessions *sessionusecase.UseCase,
	interestRepositories ...interestRepository,
) *UseCase {
	var interests interestRepository
	if len(interestRepositories) > 0 {
		interests = interestRepositories[0]
	}
	return &UseCase{profiles: profiles, avatars: avatars, sessions: sessions, interests: interests}
}

// Find возвращает публичный профиль пользователя по логину, email или телефону.
func (u *UseCase) Find(
	ctx context.Context,
	sessionToken string,
	login string,
	preview ...string,
) (domain.Profile, error) {
	viewerID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.ReadByLogin(ctx, strings.TrimSpace(login))
	if err != nil {
		report.Failure(ctx, "profile", "search profile", err)
		return domain.Profile{}, err
	}
	if !strings.EqualFold(profile.Nickname, strings.TrimSpace(login)) && !strings.EqualFold(profile.UID, strings.TrimSpace(login)) {
		return domain.Profile{}, ErrProfileNotFound
	}
	return u.publicProfile(ctx, profile, viewerID, preview)
}

// SearchByID возвращает публичный профиль пользователя по ID
func (u *UseCase) SearchByID(
	ctx context.Context,
	sessionToken string,
	id int64,
) (domain.Profile, error) {
	viewerID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.ReadByID(ctx, id)
	if err != nil {
		report.Failure(ctx, "profile", "search profile by id", err)
		return domain.Profile{}, err
	}
	return u.publicProfile(ctx, profile, viewerID, nil)
}

// FindByUUID возвращает публичный профиль пользователя по UUID.
func (u *UseCase) FindByUUID(
	ctx context.Context,
	sessionToken string,
	uuid string,
	preview ...string,
) (domain.Profile, error) {
	viewerID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.SearchByUUID(ctx, strings.TrimSpace(uuid))
	if err != nil {
		report.Failure(ctx, "profile", "search profile by uuid", err)
		return domain.Profile{}, err
	}
	return u.publicProfile(ctx, profile, viewerID, preview)
}

// publicProfile применяет проверку к карточке до формирования ответа.
func (u *UseCase) publicProfile(ctx context.Context, profile domain.Profile, viewerID int64, preview []string) (domain.Profile, error) {
	profile, err := u.attachAvatars(ctx, profile)
	if err != nil {
		return domain.Profile{}, err
	}
	mode := ""
	if len(preview) > 0 {
		mode = preview[0]
	}
	return u.profiles.ProjectPublicProfile(ctx, profile, viewerID, mode)
}

// Current возвращает текущий профиль с актуальным списком аватарок.
func (u *UseCase) Current(ctx context.Context, sessionToken string) (domain.Profile, error) {
	userID, _, err := u.sessions.Read(sessionToken)
	if err != nil {
		return domain.Profile{}, err
	}
	profile, err := u.profiles.ReadByID(ctx, userID)
	if err != nil {
		report.Failure(ctx, "profile", "read current profile", err)
		return domain.Profile{}, err
	}
	return u.attachAvatars(ctx, profile)
}

// Interests возвращает публичный список интересов пользователя.
func (u *UseCase) Interests(ctx context.Context, profileUID string, privacy ...string) (domain.ProfileInterestsResponse, error) {
	if u.interests == nil {
		return domain.ProfileInterestsResponse{}, ErrInterestsUnavailable
	}
	var viewer int64
	if len(privacy) > 0 && privacy[0] != "" && u.sessions != nil {
		if id, _, readErr := u.sessions.Read(privacy[0]); readErr == nil {
			viewer = id
		}
	}
	preview := ""
	if len(privacy) > 1 {
		preview = privacy[1]
	}
	response, err := u.interests.ListVisible(ctx, strings.TrimSpace(profileUID), viewer, preview)
	if err != nil {
		report.Failure(ctx, "profile", "list interests", err)
	}
	return response, err
}

// AddInterest добавляет интерес текущему пользователю.
func (u *UseCase) AddInterest(ctx context.Context, sessionToken, csrfToken, name string) (domain.Interest, error) {
	if u.interests == nil {
		return domain.Interest{}, ErrInterestsUnavailable
	}
	profileID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return domain.Interest{}, err
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) == 0 || utf8.RuneCountInString(name) > 64 {
		return domain.Interest{}, ErrInvalidInterest
	}
	interest, err := u.interests.Create(ctx, profileID, name)
	if err != nil {
		report.Failure(ctx, "profile", "create interest", err)
	}
	return interest, err
}

// DeleteInterest удаляет принадлежащий текущему пользователю интерес.
func (u *UseCase) DeleteInterest(ctx context.Context, sessionToken, csrfToken, interestUID string) error {
	if u.interests == nil {
		return ErrInterestsUnavailable
	}
	profileID, err := u.sessions.Authorize(sessionToken, csrfToken)
	if err != nil {
		return err
	}
	err = u.interests.Delete(ctx, profileID, strings.TrimSpace(interestUID))
	if err != nil {
		report.Failure(ctx, "profile", "delete interest", err)
	}
	return err
}

// Popular возвращает страницу наиболее популярных пользователей.
func (u *UseCase) Popular(ctx context.Context, cursor string, limit int) (domain.PopularProfilesResponse, error) {
	repository, ok := u.profiles.(popularProfilesRepository)
	if !ok {
		return domain.PopularProfilesResponse{}, ErrPopularUnavailable
	}
	profiles, nextCursor, hasMore, err := repository.ListPopular(ctx, cursor, limit)
	if err != nil {
		report.Failure(ctx, "profile", "list popular", err)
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
	return domain.PopularProfilesResponse{Profiles: items, Cursor: cursor, Limit: limit, HasMore: hasMore, NextCursor: nextCursor}, nil
}

// attachAvatars добавляет к публичному профилю его активные аватарки
func (u *UseCase) attachAvatars(ctx context.Context, profile domain.Profile) (domain.Profile, error) {
	avatars, err := u.avatars.List(ctx, profile.ID)
	if err != nil {
		report.Failure(ctx, "profile", "load profile avatars", err)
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

	params := domain.UpdateProfileParams{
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
			report.Failure(ctx, "profile", "hash password", hashErr)
			return domain.Profile{}, hashErr
		}
		hashString := string(hash)
		params.PasswordHash = &hashString
	}

	profile, err := u.profiles.Update(ctx, userID, params)
	if err != nil {
		report.Failure(ctx, "profile", "update profile", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.refreshProfile(ctx, sessionToken))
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
		report.Failure(ctx, "profile", "create avatar", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.refreshProfile(ctx, sessionToken))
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
		report.Failure(ctx, "profile", "list avatars", err)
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
		report.Failure(ctx, "profile", "delete avatar", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.refreshProfile(ctx, sessionToken))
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
		report.Failure(ctx, "profile", "delete avatar", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.refreshProfile(ctx, sessionToken))
	}
	return err
}

func (u *UseCase) refreshProfile(ctx context.Context, session string) error {
	profile, err := u.Current(ctx, session)
	if err != nil {
		return err
	}
	return u.index.IndexProfile(ctx, profile)
}
