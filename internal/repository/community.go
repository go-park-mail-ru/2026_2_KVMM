package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/socialprivacy"
)

var (
	ErrCommunityNotFound       = domain.ErrCommunityNotFound
	ErrCommunityForbidden      = domain.ErrCommunityForbidden
	ErrCommunityMemberNotFound = domain.ErrCommunityMemberNotFound
	ErrCommunityConflict       = domain.ErrCommunityConflict
)

const communitySelectColumns = `
	c.id,
	c.uid,
	c.community_name,
	c.bio,
	c.created_at,
	c.updated_at,
	(SELECT COUNT(*) FROM community_member cm WHERE cm.community_id = c.id AND cm.deleted_at IS NULL),
	(SELECT m.media_path
	 FROM community_avatar ca
	 JOIN media m ON m.id = ca.media_id
	 WHERE ca.community_id = c.id AND ca.deleted_at IS NULL AND m.deleted_at IS NULL
	 ORDER BY ca.created_at DESC, m.id DESC
	 LIMIT 1)`

const createCommunityQuery = `
		INSERT INTO community (community_name, bio)
		VALUES ($1, $2)
		RETURNING id, uid, community_name, bio, created_at, updated_at, 0, NULL`

const createCommunityOwnerQuery = `
		INSERT INTO community_member (profile_id, community_id, role)
		VALUES ($1, $2, 'owner')`

const createCommunityAvatarAuthorizationQuery = `
		SELECT c.id
		FROM community c
		WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
			AND EXISTS (
				SELECT 1 FROM community_member cm
				WHERE cm.community_id = c.id AND cm.profile_id = $2
					AND cm.deleted_at IS NULL AND cm.role = 'owner'
			)
		FOR UPDATE OF c`

const createCommunityAvatarQuery = `
		INSERT INTO community_avatar (community_id, media_id)
		VALUES ($1, $2)`

const communityAvatarFailureQuery = `
		SELECT EXISTS(
			SELECT 1 FROM community
			WHERE uid = $1::uuid AND deleted_at IS NULL
		)`

const readCommunitiesByIDsQuery = `
		SELECT ` + communitySelectColumns + `
		FROM community c
		WHERE c.id = ANY($1::BIGINT[]) AND c.deleted_at IS NULL`

const readCommunityIDByUIDQuery = `
		SELECT id
		FROM community
		WHERE uid = $1::uuid AND deleted_at IS NULL`

const readCommunityByUIDQuery = `
		SELECT ` + communitySelectColumns + `
		FROM community c
		WHERE c.uid = $1::uuid AND c.deleted_at IS NULL`

const communityMembershipRoleQuery = `
	SELECT COALESCE((
		SELECT cm.role::text FROM community_member cm
		JOIN community c ON c.id = cm.community_id
		WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
			AND cm.profile_id = $2 AND cm.deleted_at IS NULL
	), '')`

const listCommunitiesQuery = `
		SELECT ` + communitySelectColumns + `
		FROM community c
		WHERE c.deleted_at IS NULL
			AND c.id < COALESCE((
				SELECT id FROM community WHERE uid = NULLIF($1, '')::uuid
			), 9223372036854775807)
		ORDER BY c.id DESC LIMIT $2`

const listPopularCommunitiesQuery = `
	WITH cursor AS (
		SELECT c.id, (
			SELECT COUNT(*) FROM community_member cm
			WHERE cm.community_id = c.id AND cm.deleted_at IS NULL
		) AS subscribers_count
		FROM community c
		WHERE c.uid = NULLIF($1, '')::uuid
	)
	SELECT ` + communitySelectColumns + `
	FROM community c
	WHERE c.deleted_at IS NULL
		AND ((
			SELECT COUNT(*) FROM community_member cm
			WHERE cm.community_id = c.id AND cm.deleted_at IS NULL
		), c.id) < (
			COALESCE((SELECT subscribers_count FROM cursor), 9223372036854775807),
			COALESCE((SELECT id FROM cursor), 9223372036854775807)
		)
	ORDER BY (
		SELECT COUNT(*) FROM community_member cm
		WHERE cm.community_id = c.id AND cm.deleted_at IS NULL
	) DESC, c.id DESC
	LIMIT $2`

const listCommunitiesForSearchQuery = `
	SELECT ` + communitySelectColumns + `
	FROM community c
	WHERE c.deleted_at IS NULL
	ORDER BY c.id
	LIMIT $1 OFFSET $2`

const listCommunitySubscriptionsQuery = `
		SELECT ` + communitySelectColumns + `
		FROM community_member cm
		JOIN community c ON c.id = cm.community_id
		WHERE cm.profile_id = $1 AND cm.deleted_at IS NULL AND c.deleted_at IS NULL
			AND c.id < COALESCE((
				SELECT id FROM community WHERE uid = NULLIF($2, '')::uuid
			), 9223372036854775807)
		ORDER BY c.id DESC LIMIT $3`

const listCommunitySubscriberIDsQuery = `
	SELECT cm.profile_id, p.uid::text
	FROM community_member cm
	JOIN profile p ON p.id = cm.profile_id AND p.deleted_at IS NULL
	WHERE cm.community_id = $1
		AND cm.deleted_at IS NULL
		AND cm.profile_id < COALESCE((
			SELECT id FROM profile WHERE uid = NULLIF($2, '')::uuid
		), 9223372036854775807)
	ORDER BY cm.profile_id DESC
	LIMIT $3`

const updateCommunityQuery = `
		UPDATE community c SET
			community_name = COALESCE($3, c.community_name),
			bio = COALESCE($4, c.bio),
			updated_at = NOW()
		WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
			AND EXISTS (
				SELECT 1 FROM community_member cm
				WHERE cm.community_id = c.id AND cm.profile_id = $2
					AND cm.deleted_at IS NULL AND cm.role = 'owner'
			)
		RETURNING c.id, c.uid, c.community_name, c.bio, c.created_at, c.updated_at,
			(SELECT COUNT(*) FROM community_member cm WHERE cm.community_id = c.id AND cm.deleted_at IS NULL),
			(SELECT m.media_path
			 FROM community_avatar ca
			 JOIN media m ON m.id = ca.media_id
			 WHERE ca.community_id = c.id AND ca.deleted_at IS NULL AND m.deleted_at IS NULL
			 ORDER BY ca.created_at DESC, m.id DESC
			 LIMIT 1)`

const deleteCommunityQuery = `
		UPDATE community c SET deleted_at = NOW(), updated_at = NOW()
		WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
			AND EXISTS (
				SELECT 1 FROM community_member cm
				WHERE cm.community_id = c.id AND cm.profile_id = $2
					AND cm.deleted_at IS NULL AND cm.role = 'owner'
			)
		RETURNING c.id`

const deleteCommunityMembersQuery = `
		UPDATE community_member
		SET deleted_at = NOW(), updated_at = NOW()
		WHERE community_id = $1 AND deleted_at IS NULL`

const deleteCommunityPostsQuery = `
		UPDATE post
		SET deleted_at = NOW(), updated_at = NOW()
		WHERE author_community_id = $1 AND deleted_at IS NULL`

const communityExistsByUIDQuery = `
		SELECT EXISTS(
			SELECT 1 FROM community
			WHERE uid = $1::uuid AND deleted_at IS NULL
		)`

const lockCommunityByUIDQuery = `
		SELECT id
		FROM community
		WHERE uid = $1::uuid AND deleted_at IS NULL
		FOR UPDATE`

const upsertCommunityMemberQuery = `
		INSERT INTO community_member (profile_id, community_id, role)
		VALUES ($1, $2, 'member')
		ON CONFLICT (profile_id, community_id) DO UPDATE SET
			deleted_at = NULL,
			role = CASE
				WHEN community_member.deleted_at IS NULL THEN community_member.role
				ELSE 'member'::role_enum
			END,
			updated_at = NOW()`

const unsubscribeCommunityQuery = `
		UPDATE community_member cm
		SET deleted_at = NOW(), updated_at = NOW()
		FROM community c
		WHERE cm.community_id = c.id AND c.uid = $2::uuid AND c.deleted_at IS NULL
			AND cm.profile_id = $1 AND cm.deleted_at IS NULL AND cm.role <> 'owner'`

const assignCommunityAdminQuery = `
		UPDATE community_member target
		SET role = CASE WHEN $4 THEN 'admin'::role_enum ELSE 'member'::role_enum END, updated_at = NOW()
		FROM community c, profile p
		WHERE target.community_id = c.id AND c.uid = $1::uuid AND c.deleted_at IS NULL
			AND target.profile_id = p.id AND p.uid = $2::uuid AND p.deleted_at IS NULL
			AND target.deleted_at IS NULL
			AND (($4 AND target.role IN ('member', 'admin')) OR (NOT $4 AND target.role = 'admin'))
			AND EXISTS (
				SELECT 1 FROM community_member owner
				WHERE owner.community_id = c.id AND owner.profile_id = $3
					AND owner.role = 'owner' AND owner.deleted_at IS NULL
			)`

const listCommunityMembersQuery = `
	SELECT p.uid::text, p.nickname, p.profile_name, p.surname, p.patronymic, cm.role::text
	FROM community c
	JOIN community_member cm ON cm.community_id = c.id AND cm.deleted_at IS NULL
	JOIN profile p ON p.id = cm.profile_id AND p.deleted_at IS NULL
	WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
		AND EXISTS (
			SELECT 1 FROM community_member viewer
			WHERE viewer.community_id = c.id AND viewer.profile_id = $2 AND viewer.deleted_at IS NULL
		)
		AND strpos(lower(p.nickname), lower($3)) > 0
		AND p.id < COALESCE((
			SELECT id FROM profile WHERE uid = NULLIF($4, '')::uuid
		), 9223372036854775807)
	ORDER BY p.id DESC
	LIMIT $5`

const listCommunityAdminsQuery = `
	SELECT p.uid::text, p.nickname, p.profile_name, p.surname, p.patronymic, cm.role::text
	FROM community c
	JOIN community_member cm ON cm.community_id = c.id
		AND cm.deleted_at IS NULL AND cm.role = 'admin'
	JOIN profile p ON p.id = cm.profile_id AND p.deleted_at IS NULL
	WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
		AND p.id < COALESCE((
			SELECT id FROM profile WHERE uid = NULLIF($2, '')::uuid
		), 9223372036854775807)
	ORDER BY p.id DESC
	LIMIT $3`

const authorizeCommunityPostWriteQuery = `
		SELECT c.id, c.community_name
		FROM community c
		JOIN community_member cm ON cm.community_id = c.id
		WHERE c.uid = $1::uuid AND c.deleted_at IS NULL
			AND cm.profile_id = $2 AND cm.deleted_at IS NULL
			AND cm.role IN ('owner', 'admin', 'moderator')`

// CommunityRepository выполняет SQL-операции для сообществ и их участников
type CommunityRepository struct {
	pool     dbPool
	mediaDir string
	mediaURL string
}

// NewCommunityRepository создаёт репозиторий сообществ
func NewCommunityRepository(pool dbPool, media ...string) *CommunityRepository {
	mediaDir, mediaURL := "./internal/store/media", "/api/media"
	if len(media) > 0 && strings.TrimSpace(media[0]) != "" {
		mediaDir = media[0]
	}
	if len(media) > 1 && strings.TrimSpace(media[1]) != "" {
		mediaURL = strings.TrimRight(media[1], "/")
	}
	return &CommunityRepository{pool: pool, mediaDir: mediaDir, mediaURL: mediaURL}
}

// Create создаёт сообщество и назначает создателя владельцем в одной транзакции
func (r *CommunityRepository) Create(ctx context.Context, ownerID int64, req domain.CreateCommunityRequest) (domain.Community, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Community{}, err
	}
	defer tx.Rollback(ctx)
	community, err := scanCommunity(tx.QueryRow(ctx, createCommunityQuery, strings.TrimSpace(req.Name), strings.TrimSpace(req.Bio)))
	if err != nil {
		return domain.Community{}, normalizeCommunityError(err)
	}
	if _, err := tx.Exec(ctx, createCommunityOwnerQuery, ownerID, community.ID); err != nil {
		return domain.Community{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Community{}, err
	}
	community.SubscribersCount = 1
	return community, nil
}

// CreateAvatar сохраняет изображение и назначает его аватаром сообщества.
func (r *CommunityRepository) CreateAvatar(ctx context.Context, profileID int64, communityUID string, req domain.UploadAvatarRequest) (domain.Avatar, error) {
	if profileID <= 0 || len(req.Data) == 0 || len(req.Data) > domain.MaxAvatarSize {
		return domain.Avatar{}, ErrInvalidAvatar
	}
	extension, ok := avatarExtension(req.Data)
	if !ok {
		return domain.Avatar{}, ErrInvalidAvatar
	}
	fileName, err := randomAvatarName(extension)
	if err != nil {
		return domain.Avatar{}, err
	}
	relativePath := filepath.ToSlash(filepath.Join("community_avatars", fileName))
	localPath := filepath.Join(r.mediaDir, filepath.FromSlash(relativePath))
	publicPath := r.mediaURL + "/" + relativePath
	if err := os.MkdirAll(filepath.Dir(localPath), 0o755); err != nil {
		return domain.Avatar{}, fmt.Errorf("create community avatar directory: %w", err)
	}
	if err := os.WriteFile(localPath, req.Data, 0o644); err != nil {
		return domain.Avatar{}, fmt.Errorf("save community avatar file: %w", err)
	}
	removeFile := true
	defer func() {
		if removeFile {
			_ = os.Remove(localPath)
		}
	}()

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Avatar{}, err
	}
	defer tx.Rollback(ctx)
	var communityID int64
	if err := tx.QueryRow(ctx, createCommunityAvatarAuthorizationQuery, communityUID, profileID).Scan(&communityID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			var exists bool
			if lookupErr := r.pool.QueryRow(ctx, communityAvatarFailureQuery, communityUID).Scan(&exists); lookupErr != nil {
				return domain.Avatar{}, lookupErr
			}
			if !exists {
				return domain.Avatar{}, ErrCommunityNotFound
			}
			return domain.Avatar{}, ErrCommunityForbidden
		}
		return domain.Avatar{}, err
	}

	var avatar domain.Avatar
	var uid pgtype.UUID
	if err := tx.QueryRow(ctx, createMediaQuery, publicPath).Scan(&avatar.ID, &uid, &avatar.CreatedAt); err != nil {
		return domain.Avatar{}, err
	}
	if _, err := tx.Exec(ctx, createCommunityAvatarQuery, communityID, avatar.ID); err != nil {
		return domain.Avatar{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Avatar{}, err
	}
	removeFile = false
	avatar.UID = uuidString(uid)
	avatar.URL = publicPath
	return avatar, nil
}

// ReadByIDs пакетно читает сообщества по внутренним ID для Posts service
func (r *CommunityRepository) ReadByIDs(ctx context.Context, ids []int64) ([]domain.Community, error) {
	if len(ids) == 0 {
		return []domain.Community{}, nil
	}
	rows, err := r.pool.Query(ctx, readCommunitiesByIDsQuery, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCommunities(rows)
}

// ReadByUIDs resolves search hits against active communities in one query.
func (r *CommunityRepository) ReadByUIDs(ctx context.Context, uids []string) ([]domain.Community, error) {
	rows, err := r.pool.Query(ctx, "SELECT "+communitySelectColumns+" FROM community c WHERE c.uid = ANY($1::uuid[]) AND c.deleted_at IS NULL", uids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCommunities(rows)
}

// CommunityIDByUID возращает ID по UID
func (r *CommunityRepository) CommunityIDByUID(ctx context.Context, uid string) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, readCommunityIDByUIDQuery, uid).Scan(&id)
	if err != nil {
		return 0, normalizeCommunityError(err)
	}
	return id, nil
}

// Read возвращает активное сообщество по UUID
func (r *CommunityRepository) Read(ctx context.Context, uid string) (domain.Community, error) {
	community, err := scanCommunity(r.pool.QueryRow(ctx, readCommunityByUIDQuery, uid))
	return community, normalizeCommunityError(err)
}

// MembershipRole возвращает активную роль профиля или пустую строку.
func (r *CommunityRepository) MembershipRole(ctx context.Context, uid string, profileID int64) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx, communityMembershipRoleQuery, uid, profileID).Scan(&role)
	return role, err
}

// List возвращает страницу активных сообществ
func (r *CommunityRepository) List(ctx context.Context, cursor string, limit int) (domain.CommunityPage, error) {
	rows, err := r.pool.Query(ctx, listCommunitiesQuery, cursor, limit+1)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	defer rows.Close()
	items, err := scanCommunities(rows)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	nextCursor := ""
	if more && len(items) > 0 {
		nextCursor = items[len(items)-1].UID
	}
	return domain.CommunityPage{Communities: items, Cursor: cursor, Limit: limit, HasMore: more, NextCursor: nextCursor}, nil
}

// ListPopular возвращает сообщества, отсортированные по числу активных подписчиков.
func (r *CommunityRepository) ListPopular(ctx context.Context, cursor string, limit int) (domain.CommunityPage, error) {
	rows, err := r.pool.Query(ctx, listPopularCommunitiesQuery, cursor, limit+1)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	defer rows.Close()
	items, err := scanCommunities(rows)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	nextCursor := ""
	if hasMore && len(items) > 0 {
		nextCursor = items[len(items)-1].UID
	}
	return domain.CommunityPage{Communities: items, Cursor: cursor, Limit: limit, HasMore: hasMore, NextCursor: nextCursor}, nil
}

// ListForSearch возвращает страницу активных сообществ для пересборки поискового индекса
func (r *CommunityRepository) ListForSearch(ctx context.Context, offset, limit int) ([]domain.Community, error) {
	if offset < 0 || limit <= 0 {
		return nil, fmt.Errorf("invalid search page: offset=%d limit=%d", offset, limit)
	}
	rows, err := r.pool.Query(ctx, listCommunitiesForSearchQuery, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanCommunities(rows)
}

// ListSubscriptions возвращает сообщества, на которые подписан профиль
func (r *CommunityRepository) ListSubscriptions(ctx context.Context, profileID int64, cursor string, limit int) (domain.CommunityPage, error) {
	rows, err := r.pool.Query(ctx, listCommunitySubscriptionsQuery, profileID, cursor, limit+1)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	defer rows.Close()
	items, err := scanCommunities(rows)
	if err != nil {
		return domain.CommunityPage{}, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	nextCursor := ""
	if more && len(items) > 0 {
		nextCursor = items[len(items)-1].UID
	}
	return domain.CommunityPage{Communities: items, Cursor: cursor, Limit: limit, HasMore: more, NextCursor: nextCursor}, nil
}

// ListVisibleSubscriptions ограничивает выдачу подписок настройками профиля.
func (r *CommunityRepository) ListVisibleSubscriptions(ctx context.Context, profileUID string, profileID, viewer int64, preview, cursor string, limit int) (domain.CommunityPage, error) {
	allowed, err := socialprivacy.New(NewSocialPrivacyRepository(r.pool)).CanView(ctx, viewer, profileUID, preview, "communities")
	if err != nil {
		return domain.CommunityPage{}, err
	}
	if !allowed {
		return domain.CommunityPage{Communities: []domain.Community{}, HasMore: false}, nil
	}
	return r.ListSubscriptions(ctx, profileID, cursor, limit)
}

// ListSubscriberIDs возвращает внутренние ID активных участников сообщества одной страницей.
func (r *CommunityRepository) ListSubscriberIDs(ctx context.Context, communityID int64, cursor string, limit int) ([]int64, string, bool, error) {
	rows, err := r.pool.Query(ctx, listCommunitySubscriberIDsQuery, communityID, cursor, limit+1)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	ids := make([]int64, 0, limit+1)
	uids := make([]string, 0, limit+1)
	for rows.Next() {
		var profileID int64
		var profileUID string
		if err := rows.Scan(&profileID, &profileUID); err != nil {
			return nil, "", false, err
		}
		ids = append(ids, profileID)
		uids = append(uids, profileUID)
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	hasMore := len(ids) > limit
	if hasMore {
		ids = ids[:limit]
		uids = uids[:limit]
	}
	nextCursor := ""
	if hasMore && len(uids) > 0 {
		nextCursor = uids[len(uids)-1]
	}
	return ids, nextCursor, hasMore, nil
}

// Update изменяет сообщество, если запрос делает его владелец или администратор
func (r *CommunityRepository) Update(ctx context.Context, actorID int64, uid string, req domain.UpdateCommunityRequest) (domain.Community, error) {
	var name, bio any
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if req.Bio != nil {
		bio = strings.TrimSpace(*req.Bio)
	}
	community, err := scanCommunity(r.pool.QueryRow(ctx, updateCommunityQuery, uid, actorID, name, bio))
	if err != nil {
		return domain.Community{}, normalizeCommunityError(err)
	}
	return community, nil
}

// Delete мягко удаляет сообщество, его участников и публикации транзакционно
func (r *CommunityRepository) Delete(ctx context.Context, actorID int64, uid string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var communityID int64
	err = tx.QueryRow(ctx, deleteCommunityQuery, uid, actorID).Scan(&communityID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return r.communityDeleteFailure(ctx, uid)
		}
		return err
	}
	if _, err := tx.Exec(ctx, deleteCommunityMembersQuery, communityID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, deleteCommunityPostsQuery, communityID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *CommunityRepository) communityDeleteFailure(ctx context.Context, uid string) error {
	var exists bool
	if err := r.pool.QueryRow(ctx, communityExistsByUIDQuery, uid).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrCommunityNotFound
	}
	return ErrCommunityForbidden
}

// Subscribe добавляет участника или восстанавливает ранее удалённую подписку
func (r *CommunityRepository) Subscribe(ctx context.Context, profileID int64, uid string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var communityID int64
	if err := tx.QueryRow(ctx, lockCommunityByUIDQuery, uid).Scan(&communityID); err != nil {
		return normalizeCommunityError(err)
	}
	if _, err := tx.Exec(ctx, upsertCommunityMemberQuery, profileID, communityID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Unsubscribe удаляет подписку участника, не позволяя владельцу покинуть своё сообщество
func (r *CommunityRepository) Unsubscribe(ctx context.Context, profileID int64, uid string) error {
	result, err := r.pool.Exec(ctx, unsubscribeCommunityQuery, profileID, uid)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrCommunityMemberNotFound
	}
	return nil
}

// AssignAdmin назначает администратором уже подписанного участника (вызвать может только владелец)
func (r *CommunityRepository) AssignAdmin(ctx context.Context, ownerID int64, profileUID, uid string, grant bool) error {
	result, err := r.pool.Exec(ctx, assignCommunityAdminQuery, uid, profileUID, ownerID, grant)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrCommunityForbidden
	}
	return nil
}

func (r *CommunityRepository) ListMembers(ctx context.Context, uid string, viewerID int64, query, cursor string, limit int) (domain.CommunityMembersPage, error) {
	rows, err := r.pool.Query(ctx, listCommunityMembersQuery, uid, viewerID, query, cursor, limit+1)
	if err != nil {
		return domain.CommunityMembersPage{}, err
	}
	defer rows.Close()
	members := make([]domain.CommunityMember, 0, limit+1)
	for rows.Next() {
		var member domain.CommunityMember
		if err := rows.Scan(&member.UID, &member.Nickname, &member.ProfileName, &member.Surname, &member.Patronymic, &member.Role); err != nil {
			return domain.CommunityMembersPage{}, err
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return domain.CommunityMembersPage{}, err
	}
	rows.Close()
	if viewer, ok := domain.PrivacyViewerFromContext(ctx); ok {
		profiles := make([]domain.ShortProfile, len(members))
		for i := range members {
			profiles[i] = members[i].ShortProfile
		}
		profiles, err = socialprivacy.New(NewSocialPrivacyRepository(r.pool)).ProjectShortProfiles(ctx, viewer, profiles)
		if err != nil {
			return domain.CommunityMembersPage{}, err
		}
		for i := range members {
			members[i].ShortProfile = profiles[i]
		}
	}

	more := len(members) > limit
	if more {
		members = members[:limit]
	}
	nextCursor := ""
	if more && len(members) > 0 {
		nextCursor = members[len(members)-1].UID
	}
	return domain.CommunityMembersPage{Members: members, Cursor: cursor, Limit: limit, HasMore: more, NextCursor: nextCursor}, rows.Err()
}

// ListAdmins возвращает страницу назначенных администраторов без владельца.
func (r *CommunityRepository) ListAdmins(ctx context.Context, uid, cursor string, limit int) (domain.CommunityAdminsPage, error) {
	rows, err := r.pool.Query(ctx, listCommunityAdminsQuery, uid, cursor, limit+1)
	if err != nil {
		return domain.CommunityAdminsPage{}, err
	}
	defer rows.Close()
	admins := make([]domain.CommunityMember, 0, limit+1)
	for rows.Next() {
		var admin domain.CommunityMember
		if err := rows.Scan(&admin.UID, &admin.Nickname, &admin.ProfileName, &admin.Surname, &admin.Patronymic, &admin.Role); err != nil {
			return domain.CommunityAdminsPage{}, err
		}
		admins = append(admins, admin)
	}
	if err := rows.Err(); err != nil {
		return domain.CommunityAdminsPage{}, err
	}
	rows.Close()
	if viewer, ok := domain.PrivacyViewerFromContext(ctx); ok {
		profiles := make([]domain.ShortProfile, len(admins))
		for i := range admins {
			profiles[i] = admins[i].ShortProfile
		}
		profiles, err = socialprivacy.New(NewSocialPrivacyRepository(r.pool)).ProjectShortProfiles(ctx, viewer, profiles)
		if err != nil {
			return domain.CommunityAdminsPage{}, err
		}
		for i := range admins {
			admins[i].ShortProfile = profiles[i]
		}
	}

	more := len(admins) > limit
	if more {
		admins = admins[:limit]
	}
	nextCursor := ""
	if more && len(admins) > 0 {
		nextCursor = admins[len(admins)-1].UID
	}
	return domain.CommunityAdminsPage{Admins: admins, Cursor: cursor, Limit: limit, HasMore: more, NextCursor: nextCursor}, rows.Err()
}

// AuthorizePostWrite возвращает сообщество, если пользователь может публиковать от его имени
func (r *CommunityRepository) AuthorizePostWrite(ctx context.Context, profileID int64, uid string) (int64, string, error) {
	var communityID int64
	var communityName string
	err := r.pool.QueryRow(ctx, authorizeCommunityPostWriteQuery, uid, profileID).Scan(&communityID, &communityName)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", ErrCommunityForbidden
		}
		return 0, "", err
	}
	return communityID, communityName, nil
}

func scanCommunity(row rowScanner) (domain.Community, error) {
	var id int64
	var uid pgtype.UUID
	var name, bio pgtype.Text
	var created, updated pgtype.Timestamptz
	var avatarURL pgtype.Text
	var subscribers int64
	if err := row.Scan(&id, &uid, &name, &bio, &created, &updated, &subscribers, &avatarURL); err != nil {
		return domain.Community{}, err
	}
	community := domain.Community{ID: id, UID: uuidString(uid), Name: name.String, Bio: bio.String, CreatedAt: created.Time, UpdatedAt: timestampPointer(updated), SubscribersCount: subscribers}
	if avatarURL.Valid {
		community.AvatarURL = &avatarURL.String
	}
	return community, nil
}

func scanCommunities(rows pgx.Rows) ([]domain.Community, error) {
	items := make([]domain.Community, 0)
	for rows.Next() {
		item, err := scanCommunity(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func normalizeCommunityError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrCommunityNotFound
	}
	if isUniqueViolation(err) {
		return ErrCommunityConflict
	}
	return err
}
