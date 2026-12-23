package community

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/report"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrUnauthorized            = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF             = sessionusecase.ErrInvalidCSRF
	ErrCommunityNotFound       = domain.ErrCommunityNotFound
	ErrCommunityForbidden      = domain.ErrCommunityForbidden
	ErrCommunityMemberNotFound = domain.ErrCommunityMemberNotFound
	ErrCommunityConflict       = domain.ErrCommunityConflict
	ErrProfileNotFound         = domain.ErrProfileNotFound
	ErrInvalidCommunity        = errors.New("invalid community data")
	ErrInvalidAvatar           = domain.ErrInvalidAvatar
	ErrPopularUnavailable      = errors.New("popular communities repository unavailable")
	ErrInvalidCommunityTopic   = errors.New("community topic must contain 1 to 64 characters")
	ErrCommunityTopicLimit     = domain.ErrCommunityTopicLimit
	ErrCommunityTopicNotFound  = domain.ErrCommunityTopicNotFound
	ErrCommunityTopicConflict  = domain.ErrCommunityTopicConflict
)

type communityRepository interface {
	ListVisibleSubscriptions(context.Context, string, int64, int64, string, string, int) (domain.CommunityPage, error)
	Create(context.Context, int64, domain.CreateCommunityRequest) (domain.Community, error)
	Read(context.Context, string) (domain.Community, error)
	MembershipRole(context.Context, string, int64) (string, error)
	List(context.Context, string, int) (domain.CommunityPage, error)
	ListSubscriptions(context.Context, int64, string, int) (domain.CommunityPage, error)
	CommunityIDByUID(context.Context, string) (int64, error)
	ListSubscriberIDs(context.Context, int64, string, int) ([]int64, string, bool, error)
	Update(context.Context, int64, string, domain.UpdateCommunityRequest) (domain.Community, error)
	Delete(context.Context, int64, string) error
	Subscribe(context.Context, int64, string) error
	Unsubscribe(context.Context, int64, string) error
	AssignAdmin(context.Context, int64, string, string, bool) error
	ListMembers(context.Context, string, int64, string, string, int) (domain.CommunityMembersPage, error)
	ListAdmins(context.Context, string, string, int) (domain.CommunityAdminsPage, error)
	CreateAvatar(context.Context, int64, string, domain.UploadAvatarRequest) (domain.Avatar, error)
}

type subscriberProfileReader interface {
	GetVisibleProfilesByIDs(context.Context, []int64, int64, string) ([]domain.VisibleProfile, error)
	GetProfileIDByUID(context.Context, string) (int64, error)
}

type communityTopicRepository interface {
	Create(context.Context, int64, string, string) (domain.CommunityTopic, error)
	List(context.Context, string) (domain.CommunityTopicsResponse, error)
	Delete(context.Context, int64, string, string) error
}

type popularCommunityRepository interface {
	ListPopular(context.Context, string, int) (domain.CommunityPage, error)
}

type searchIndex interface {
	IndexCommunity(context.Context, domain.Community) error
	DeleteDocument(context.Context, string, string) error
}

func (u *CommunityUseCase) SetSearchIndex(index searchIndex) { u.index = index }

type CommunityUseCase struct {
	index       searchIndex
	communities communityRepository
	sessions    *sessionusecase.UseCase
	profiles    subscriberProfileReader
	topics      communityTopicRepository
}

func NewCommunityUseCase(communities communityRepository, sessions *sessionusecase.UseCase, profiles subscriberProfileReader) *CommunityUseCase {
	return &CommunityUseCase{communities: communities, sessions: sessions, profiles: profiles}
}

// SetTopicsRepository подключает хранилище тематик после создания основного usecase.
func (u *CommunityUseCase) SetTopicsRepository(topics communityTopicRepository) { u.topics = topics }

func (u *CommunityUseCase) Create(ctx context.Context, session, csrf string, req domain.CreateCommunityRequest) (domain.Community, error) {
	userID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return domain.Community{}, err
	}
	req.Name = strings.TrimSpace(req.Name)
	req.Bio = strings.TrimSpace(req.Bio)
	if utf8.RuneCountInString(req.Name) < 2 || utf8.RuneCountInString(req.Name) > 128 || utf8.RuneCountInString(req.Bio) > 256 {
		return domain.Community{}, ErrInvalidCommunity
	}
	community, err := u.communities.Create(ctx, userID, req)
	if err != nil {
		report.Failure(ctx, "community", "create", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.index.IndexCommunity(ctx, community))
	}
	return community, err
}

func (u *CommunityUseCase) Read(ctx context.Context, uid, session string) (domain.CommunityDetails, error) {
	community, err := u.communities.Read(ctx, uid)
	if err != nil {
		report.Failure(ctx, "community", "read", err)
		return domain.CommunityDetails{}, err
	}
	details := domain.CommunityDetails{Community: community}
	if session != "" {
		profileID, _, readErr := u.sessions.Read(session)
		if readErr != nil {
			return domain.CommunityDetails{}, readErr
		}
		role, err := u.communities.MembershipRole(ctx, uid, profileID)
		if err != nil {
			return domain.CommunityDetails{}, err
		}
		details.IsSubscribed = role != ""
		details.CanEdit = role == "owner"
		details.CanModeratePosts = role == "owner" || role == "admin"
		details.CanDelete = role == "owner"
	}
	return details, nil
}

func (u *CommunityUseCase) List(ctx context.Context, cursor string, limit int) (domain.CommunityPage, error) {
	page, err := u.communities.List(ctx, cursor, limit)
	if err != nil {
		report.Failure(ctx, "community", "list", err)
	}
	return page, err
}

// Popular возвращает сообщества, отсортированные по числу активных участников.
func (u *CommunityUseCase) Popular(ctx context.Context, cursor string, limit int) (domain.CommunityPage, error) {
	repository, ok := u.communities.(popularCommunityRepository)
	if !ok {
		return domain.CommunityPage{}, ErrPopularUnavailable
	}
	page, err := repository.ListPopular(ctx, cursor, limit)
	if err != nil {
		report.Failure(ctx, "community", "list popular", err)
	}
	return page, err
}

func (u *CommunityUseCase) Update(ctx context.Context, session, csrf, uid string, req domain.UpdateCommunityRequest) (domain.Community, error) {
	userID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return domain.Community{}, err
	}
	if req.Name == nil && req.Bio == nil {
		return domain.Community{}, ErrInvalidCommunity
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(name) > 128 {
			return domain.Community{}, ErrInvalidCommunity
		}
		req.Name = &name
	}
	if req.Bio != nil {
		bio := strings.TrimSpace(*req.Bio)
		if utf8.RuneCountInString(bio) > 256 {
			return domain.Community{}, ErrInvalidCommunity
		}
		req.Bio = &bio
	}
	community, err := u.communities.Update(ctx, userID, uid, req)
	if err != nil {
		report.Failure(ctx, "community", "update", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.index.IndexCommunity(ctx, community))
	}
	return community, err
}

func (u *CommunityUseCase) Delete(ctx context.Context, session, csrf, uid string) error {
	userID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return err
	}
	if err = u.communities.Delete(ctx, userID, uid); err != nil {
		report.Failure(ctx, "community", "delete", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.index.DeleteDocument(ctx, "communities", uid))
	}
	return err
}

func (u *CommunityUseCase) Subscribe(ctx context.Context, session, csrf, uid string) error {
	userID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return err
	}
	if err = u.communities.Subscribe(ctx, userID, uid); err != nil {
		report.Failure(ctx, "community", "subscribe", err)
	}
	return err
}

func (u *CommunityUseCase) Unsubscribe(ctx context.Context, session, csrf, uid string) error {
	userID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return err
	}
	if err = u.communities.Unsubscribe(ctx, userID, uid); err != nil {
		report.Failure(ctx, "community", "unsubscribe", err)
	}
	return err
}

func (u *CommunityUseCase) ListMembers(ctx context.Context, session, uid, query, cursor string, limit int) (domain.CommunityMembersPage, error) {
	profileID, _, err := u.sessions.Read(session)
	if err != nil {
		return domain.CommunityMembersPage{}, err
	}
	role, err := u.communities.MembershipRole(ctx, uid, profileID)
	if err != nil {
		return domain.CommunityMembersPage{}, err
	}
	if role == "" {
		return domain.CommunityMembersPage{}, ErrCommunityForbidden
	}
	return u.communities.ListMembers(communityViewerContext(ctx, profileID), uid, profileID, query, cursor, limit)
}

func (u *CommunityUseCase) AssignAdmin(ctx context.Context, session, csrf, communityUID, profileUID string, grant bool) error {
	ownerID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return err
	}
	if err = u.communities.AssignAdmin(ctx, ownerID, profileUID, communityUID, grant); err != nil {
		report.Failure(ctx, "community", "change admin role", err)
	}
	return err
}

// ListAdmins возвращает владельцу назначенных им администраторов.
func (u *CommunityUseCase) ListAdmins(ctx context.Context, session, communityUID, cursor string, limit int) (domain.CommunityAdminsPage, error) {
	profileID, _, err := u.sessions.Read(session)
	if err != nil {
		return domain.CommunityAdminsPage{}, err
	}
	role, err := u.communities.MembershipRole(ctx, communityUID, profileID)
	if err != nil {
		return domain.CommunityAdminsPage{}, err
	}
	if role != "owner" {
		return domain.CommunityAdminsPage{}, ErrCommunityForbidden
	}
	admins, err := u.communities.ListAdmins(communityViewerContext(ctx, profileID), communityUID, cursor, limit)
	if err != nil {
		report.Failure(ctx, "community", "list admins", err)
	}
	return admins, err
}

// UploadAvatar загружает изображение сообщества от имени владельца или администратора.
func (u *CommunityUseCase) UploadAvatar(ctx context.Context, session, csrf, communityUID string, req domain.UploadAvatarRequest) (domain.Avatar, error) {
	profileID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return domain.Avatar{}, err
	}
	avatar, err := u.communities.CreateAvatar(ctx, profileID, communityUID, req)
	if err != nil {
		report.Failure(ctx, "community", "upload avatar", err)
	} else if u.index != nil {
		report.IndexError(ctx, u.refreshCommunity(ctx, communityUID, session))
	}
	return avatar, err
}

func (u *CommunityUseCase) Subscriptions(ctx context.Context, session, cursor string, limit int) (domain.CommunityPage, error) {
	profileID, _, err := u.sessions.Read(session)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	page, err := u.communities.ListSubscriptions(ctx, profileID, cursor, limit)
	if err != nil {
		report.Failure(ctx, "community", "list subscriptions", err)
	}
	return page, err
}

// ProfileSubscriptions возвращает публичный список сообществ, на которые подписан профиль.
func (u *CommunityUseCase) ProfileSubscriptions(ctx context.Context, profileUID, cursor string, limit int, privacy ...string) (domain.CommunityPage, error) {
	profileID, err := u.profiles.GetProfileIDByUID(ctx, profileUID)
	if err != nil {
		report.Failure(ctx, "community", "read subscription profile", err)
		return domain.CommunityPage{}, err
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
	page, err := u.communities.ListVisibleSubscriptions(ctx, profileUID, profileID, viewer, preview, cursor, limit)
	if err != nil {
		report.Failure(ctx, "community", "list profile subscriptions", err)
	}
	return page, err
}

// Subscribers возвращает публичные данные участников сообщества с постраничной загрузкой.
func (u *CommunityUseCase) Subscribers(ctx context.Context, communityUID, cursor string, limit int, privacy ...string) (domain.CommunitySubscribersResponse, error) {
	communityID, err := u.communities.CommunityIDByUID(ctx, communityUID)
	if err != nil {
		report.Failure(ctx, "community", "read subscribers community", err)
		return domain.CommunitySubscribersResponse{}, err
	}
	ids, nextCursor, hasMore, err := u.communities.ListSubscriberIDs(ctx, communityID, cursor, limit)
	if err != nil {
		report.Failure(ctx, "community", "list subscriber ids", err)
		return domain.CommunitySubscribersResponse{}, err
	}
	var viewerID int64
	if len(privacy) > 0 && privacy[0] != "" && u.sessions != nil {
		if id, _, readErr := u.sessions.Read(privacy[0]); readErr == nil {
			viewerID = id
		}
	}
	preview := ""
	if len(privacy) > 1 {
		preview = privacy[1]
	}
	visible, err := u.profiles.GetVisibleProfilesByIDs(ctx, ids, viewerID, preview)

	if err != nil {
		report.Failure(ctx, "community", "read subscriber profiles", err)
		return domain.CommunitySubscribersResponse{}, err
	}
	byID := make(map[int64]domain.VisibleProfile, len(visible))
	for _, item := range visible {
		byID[item.Profile.ID] = item
	}
	items := make([]domain.ShortProfile, 0, len(ids))
	for _, id := range ids {
		item, ok := byID[id]
		if !ok {
			continue
		}
		profile := item.Profile
		var avatarURL *string
		if len(profile.AvatarURLs) > 0 && profile.AvatarURLs[0] != "" {
			avatarURL = &profile.AvatarURLs[0]
		}
		items = append(items, domain.ShortProfile{
			ID: profile.ID, UID: profile.UID, Nickname: profile.Nickname,
			ProfileName: profile.ProfileName, Surname: profile.Surname,
			Patronymic: profile.Patronymic, AvatarURL: avatarURL, InteractionDisabled: item.InteractionDisabled, BlockedByMe: item.BlockedByMe,
		})
	}
	return domain.CommunitySubscribersResponse{
		Profiles: items, Cursor: cursor, Limit: limit, HasMore: hasMore, NextCursor: nextCursor, CommunityUID: communityUID,
	}, nil
}

// Topics возвращает публичный список тематик сообщества.
func (u *CommunityUseCase) Topics(ctx context.Context, communityUID string) (domain.CommunityTopicsResponse, error) {
	if u.topics == nil {
		return domain.CommunityTopicsResponse{}, errors.New("community topics repository unavailable")
	}
	response, err := u.topics.List(ctx, strings.TrimSpace(communityUID))
	if err != nil {
		report.Failure(ctx, "community", "list topics", err)
	}
	return response, err
}

// AddTopic добавляет тематику сообществу от имени владельца или администратора.
func (u *CommunityUseCase) AddTopic(ctx context.Context, session, csrf, communityUID, name string) (domain.CommunityTopic, error) {
	if u.topics == nil {
		return domain.CommunityTopic{}, errors.New("community topics repository unavailable")
	}
	profileID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return domain.CommunityTopic{}, err
	}
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) == 0 || utf8.RuneCountInString(name) > 64 {
		return domain.CommunityTopic{}, ErrInvalidCommunityTopic
	}
	topic, err := u.topics.Create(ctx, profileID, communityUID, name)
	if err != nil {
		report.Failure(ctx, "community", "create topic", err)
	}
	return topic, err
}

// DeleteTopic удаляет тематику сообщества от имени владельца или администратора.
func (u *CommunityUseCase) DeleteTopic(ctx context.Context, session, csrf, communityUID, topicUID string) error {
	if u.topics == nil {
		return errors.New("community topics repository unavailable")
	}
	profileID, err := u.sessions.Authorize(session, csrf)
	if err != nil {
		return err
	}
	err = u.topics.Delete(ctx, profileID, communityUID, strings.TrimSpace(topicUID))
	if err != nil {
		report.Failure(ctx, "community", "delete topic", err)
	}
	return err
}

func communityViewerContext(ctx context.Context, id int64) context.Context {
	viewer, ok := domain.PrivacyViewerFromContext(ctx)
	if !ok {
		return ctx
	}
	viewer.ID = id
	return domain.WithPrivacyViewer(ctx, viewer)
}

func (u *CommunityUseCase) refreshCommunity(ctx context.Context, uid, session string) error {
	details, err := u.Read(ctx, uid, session)
	if err != nil {
		return err
	}
	return u.index.IndexCommunity(ctx, details.Community)
}
