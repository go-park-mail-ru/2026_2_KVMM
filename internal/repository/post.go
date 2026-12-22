package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kvmm/internal/domain"
	"kvmm/internal/logging"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"go.uber.org/zap"
)

var (
	ErrPostNotFound                = domain.ErrPostNotFound
	ErrPostAlreadyReposted         = domain.ErrPostAlreadyReposted
	ErrRepostNotFound              = domain.ErrRepostNotFound
	ErrInvalidPostAuthor           = domain.ErrInvalidPostAuthor
	ErrProfileServiceUnavailable   = domain.ErrProfileServiceUnavailable
	ErrCommunityServiceUnavailable = domain.ErrCommunityServiceUnavailable
)

const postColumns = `
	post.id,
	post.uid,
	post.post_text,
	post.author_profile_id,
	post.author_community_id,
	post.repost_from,
	post.created_at,
	post.updated_at,
	post.deleted_at,
	post.likes_count,
	post.comments_count,
	post.reposts_count`

const postReturningColumns = `
	id,
	uid,
	post_text,
	author_profile_id,
	author_community_id,
	repost_from,
	created_at,
	updated_at,
	deleted_at,
	likes_count,
	comments_count,
	reposts_count`

const updatePostByUUIDQuery = `
	UPDATE post
	SET post_text = $1, updated_at = NOW()
	WHERE uid = $2::uuid
		AND author_profile_id = $3
		AND deleted_at IS NULL
	RETURNING ` + postReturningColumns

const deletePostByUUIDQuery = `
	UPDATE post
	SET deleted_at = NOW()
	WHERE uid = $1::uuid
		AND author_profile_id = $2
		AND deleted_at IS NULL`

const createRepostByUUIDQuery = `
	INSERT INTO post (post_text, author_profile_id, repost_from)
	SELECT NULL, $1, source.id
	FROM post source
	WHERE source.uid = $2::uuid
		AND source.deleted_at IS NULL
		AND (source.suggested_community_id IS NULL OR source.suggestion_status = 'approved')
	RETURNING ` + postReturningColumns

const removeRepostByUUIDQuery = `
	UPDATE post AS repost
	SET deleted_at = CURRENT_TIMESTAMP,
		updated_at = CURRENT_TIMESTAMP
	FROM post AS source
	WHERE source.uid = $2::uuid
		AND repost.author_profile_id = $1
		AND repost.repost_from = source.id
		AND repost.deleted_at IS NULL
	RETURNING repost.uid`

const readPostParentsQuery = `
	WITH RECURSIVE parent_posts AS (
		SELECT id, repost_from
		FROM post
		WHERE id = ANY($1::BIGINT[])
			AND deleted_at IS NULL

		UNION

		SELECT source.id, source.repost_from
		FROM post source
		JOIN parent_posts child ON child.repost_from = source.id
		WHERE source.deleted_at IS NULL
	)
	SELECT ` + postColumns + `
	FROM post
	WHERE id IN (SELECT id FROM parent_posts)`

const updateCommunityPostByUUIDQuery = `
	UPDATE post SET post_text = $1, updated_at = NOW()
	WHERE uid = $2::uuid AND author_community_id = $3 AND deleted_at IS NULL
	RETURNING ` + postReturningColumns

const deleteCommunityPostByUUIDQuery = `
	UPDATE post SET deleted_at = NOW(), updated_at = NOW()
	WHERE uid = $1::uuid AND author_community_id = $2 AND deleted_at IS NULL`

const readCommunityPostsQuery = `
	SELECT ` + postColumns + ` FROM post
	WHERE (
		author_community_id = $1
		OR (suggested_community_id = $1 AND suggestion_status = 'approved')
	) AND deleted_at IS NULL
		AND ($2 = '' OR post.id < (SELECT id FROM post WHERE uid = NULLIF($2, '')::uuid))
	ORDER BY post.id DESC LIMIT $3`

const createSuggestedCommunityPostQuery = `
	INSERT INTO post (post_text, author_profile_id, suggested_community_id, suggestion_status)
	VALUES ($1, $2, $3, 'pending')
	RETURNING ` + postReturningColumns

const readSuggestedCommunityPostsQuery = `
	SELECT ` + postColumns + `
	FROM post
	WHERE suggested_community_id = $1
		AND suggestion_status = 'pending'
		AND deleted_at IS NULL
		AND ($2 = '' OR post.id < (SELECT id FROM post WHERE uid = NULLIF($2, '')::uuid))
	ORDER BY post.id DESC
	LIMIT $3`

const approveSuggestedCommunityPostQuery = `
	UPDATE post
	SET suggestion_status = 'approved', updated_at = NOW()
	WHERE uid = $1::uuid
		AND suggested_community_id = $2
		AND suggestion_status = 'pending'
		AND deleted_at IS NULL
	RETURNING ` + postReturningColumns

const rejectSuggestedCommunityPostQuery = `
	UPDATE post
	SET deleted_at = NOW(), updated_at = NOW()
	WHERE uid = $1::uuid
		AND suggested_community_id = $2
		AND suggestion_status = 'pending'
		AND deleted_at IS NULL`

const readProfilePostsByUUIDQuery = `
	SELECT ` + postColumns + `
	FROM post
	WHERE post.author_profile_id = $1
		AND post.deleted_at IS NULL
		AND ($2 = '' OR post.id < (
			SELECT id FROM post WHERE uid = NULLIF($2, '')::uuid
		))
	ORDER BY post.id DESC
	LIMIT $3`

const readFeedPostsByUUIDQuery = `
	SELECT ` + postColumns + `
	FROM post
	WHERE post.deleted_at IS NULL
		AND ($1 = '' OR post.id < (
			SELECT id FROM post WHERE uid = NULLIF($1, '')::uuid
		))
	ORDER BY post.id DESC
	LIMIT $2`

const postLikeSummaryQuery = `
    SELECT post_id FROM profile_like
    WHERE post_id = ANY($1::BIGINT[]) AND profile_id = $2 AND deleted_at IS NULL`

const postRepostSummaryQuery = `
    SELECT repost_from FROM post
    WHERE repost_from = ANY($1::BIGINT[]) AND author_profile_id = $2 AND deleted_at IS NULL`
const likePostByUUIDQuery = `
		INSERT INTO profile_like (profile_id, post_id)
		SELECT $1, post.id
		FROM post
		WHERE post.uid = $2::uuid AND post.deleted_at IS NULL
		ON CONFLICT (profile_id, post_id) WHERE deleted_at IS NULL
		DO UPDATE SET deleted_at = NULL
		RETURNING id`
const readPostIDByUUIDQuery = `
		SELECT id FROM post WHERE uid = $1::uuid AND deleted_at IS NULL`
const removePostLikeByUUIDQuery = `
		UPDATE profile_like
		SET deleted_at = NOW()
		WHERE profile_id = $1
			AND post_id = (SELECT id FROM post WHERE uid = $2::uuid AND deleted_at IS NULL)
			AND deleted_at IS NULL`
const listPostFriendLikersQuery = `
		SELECT liked.profile_id
		FROM post target
		JOIN profile_like liked ON liked.post_id = target.id AND liked.deleted_at IS NULL
		WHERE target.uid = $1::uuid AND target.deleted_at IS NULL
			AND liked.profile_id <> $2
			AND liked.profile_id > $3
			AND EXISTS (
				SELECT 1
				FROM profile_relationship relationship
				WHERE relationship.relationships_status = 'accepted'
					AND relationship.relationships_type = 'friendship'
					AND relationship.deleted_at IS NULL
					AND (
						(relationship.profile_id_master = $2 AND relationship.profile_id_slave = liked.profile_id)
						OR (relationship.profile_id_slave = $2 AND relationship.profile_id_master = liked.profile_id)
					)
			)
		ORDER BY liked.profile_id
		LIMIT $4`

// PostRepository выполняет SQL-операции с публикациями и получает авторов от профильных сервисов
type profileServiceReader interface {
	GetProfileIDByUID(context.Context, string) (int64, error)
	GetProfilesByIDs(context.Context, []int64) ([]domain.Profile, error)
	GetVisibleProfilesByIDs(context.Context, []int64, int64, string) ([]domain.VisibleProfile, error)
}

type communityServiceReader interface {
	CommunityIDByUID(context.Context, string) (int64, error)
	GetCommunitiesByIDs(context.Context, []int64) ([]domain.Community, error)
}

type PostRepository struct {
	pool        dbPool
	profiles    profileServiceReader
	communities communityServiceReader
}

// NewPostRepository создаёт репозиторий публикаций и клиента сервиса профилей
func NewPostRepository(pool dbPool, profiles profileServiceReader, communities ...communityServiceReader) *PostRepository {
	repository := &PostRepository{pool: pool, profiles: profiles}
	if len(communities) > 0 {
		repository.communities = communities[0]
	}
	return repository
}

// CreatePostParams содержит данные для создания поста
type CreatePostParams = domain.CreatePostParams

// UpdatePostParams содержит поля поста, которые нужно изменить
type UpdatePostParams = domain.UpdatePostParams

// CreateSuggestedCommunityPostParams содержит данные предложенной публикации.
type CreateSuggestedCommunityPostParams = domain.CreateSuggestedCommunityPostParams

// Create создаёт пост и возвращает созданную запись
func (r *PostRepository) Create(
	ctx context.Context,
	params CreatePostParams,
) (domain.Post, error) {
	if (params.AuthorProfileID == nil) == (params.AuthorCommunityID == nil) {
		return domain.Post{}, ErrInvalidPostAuthor
	}

	const createPostQuery = `
		INSERT INTO post (
			post_text,
			author_profile_id,
			author_community_id
		)
		VALUES ($1, $2, $3)
		RETURNING ` + postReturningColumns

	if len(params.AttachmentUIDs) > 0 {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return domain.Post{}, err
		}
		defer tx.Rollback(ctx)
		post, err := scanPost(tx.QueryRow(ctx, createPostQuery, nullableString(params.PostText), nullableInt64(params.AuthorProfileID), nullableInt64(params.AuthorCommunityID)))
		if err != nil {
			return domain.Post{}, normalizePostError(err)
		}
		post.Attachments, err = claimAttachments(ctx, tx, "post", post.ID, params.AttachmentOwnerID, params.AttachmentUIDs)
		post.MediaCount = int64(len(post.Attachments))
		if err != nil {
			return domain.Post{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return domain.Post{}, err
		}
		if params.AuthorCommunityID != nil {
			return post, nil
		}
		posts := []domain.Post{post}
		if err = r.attachPostAuthors(ctx, posts); err != nil {
			return domain.Post{}, err
		}
		return posts[0], nil
	}

	row := r.pool.QueryRow(
		ctx,
		createPostQuery,
		nullableString(params.PostText),
		nullableInt64(params.AuthorProfileID),
		nullableInt64(params.AuthorCommunityID),
	)

	post, err := scanPost(row)
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	if params.AuthorCommunityID != nil {
		return post, nil
	}
	posts := []domain.Post{post}
	if err := r.attachPostAuthors(ctx, posts); err != nil {
		return domain.Post{}, err
	}

	return posts[0], nil
}

// CreateRepostByUUID создаёт пустую публикацию текущего пользователя со ссылкой на исходный пост.
func (r *PostRepository) CreateRepostByUUID(ctx context.Context, authorID int64, sourceUID string) (domain.Post, error) {
	post, err := scanPost(r.pool.QueryRow(ctx, createRepostByUUIDQuery, authorID, sourceUID))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	posts := []domain.Post{post}
	if err := r.attachPostAuthors(ctx, posts); err != nil {
		return domain.Post{}, err
	}
	return posts[0], nil
}

// RemoveRepostByUUID мягко удаляет активный репост текущего профиля для исходной публикации.
func (r *PostRepository) RemoveRepostByUUID(ctx context.Context, authorID int64, sourceUID string) (string, error) {
	var uid pgtype.UUID
	err := r.pool.QueryRow(ctx, removeRepostByUUIDQuery, authorID, sourceUID).Scan(&uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrRepostNotFound
	}
	if err != nil {
		return "", err
	}
	return uuidString(uid), nil
}

// CreateSuggestedCommunityPost сохраняет публикацию, ожидающую решения администрации сообщества.
func (r *PostRepository) CreateSuggestedCommunityPost(ctx context.Context, params CreateSuggestedCommunityPostParams) (domain.Post, error) {
	if len(params.AttachmentUIDs) > 0 {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return domain.Post{}, err
		}
		defer tx.Rollback(ctx)
		post, err := scanPost(tx.QueryRow(ctx, createSuggestedCommunityPostQuery, nullableString(params.PostText), params.AuthorProfileID, params.SuggestedCommunityID))
		if err != nil {
			return domain.Post{}, normalizePostError(err)
		}
		post.Attachments, err = claimAttachments(ctx, tx, "post", post.ID, params.AuthorProfileID, params.AttachmentUIDs)
		post.MediaCount = int64(len(post.Attachments))
		if err != nil {
			return domain.Post{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return domain.Post{}, err
		}
		posts := []domain.Post{post}
		if err = r.attachPostAuthors(ctx, posts); err != nil {
			return domain.Post{}, err
		}
		return posts[0], nil
	}

	post, err := scanPost(r.pool.QueryRow(
		ctx,
		createSuggestedCommunityPostQuery,
		nullableString(params.PostText),
		params.AuthorProfileID,
		params.SuggestedCommunityID,
	))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	posts := []domain.Post{post}
	if err := r.attachPostAuthors(ctx, posts); err != nil {
		return domain.Post{}, err
	}
	return posts[0], nil
}

// ReadByID возвращает активный пост по ID
func (r *PostRepository) ReadByID(
	ctx context.Context,
	id int64) (domain.Post, error) {

	const readPostByIDQuery = `
		SELECT ` + postColumns + `
		FROM post
		WHERE post.id = $1
			AND post.deleted_at IS NULL`

	post, err := scanPost(r.pool.QueryRow(ctx, readPostByIDQuery, id))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	return post, nil
}

// UpdateByUUID изменяет пост текущего пользователя напрямую по UUID
func (r *PostRepository) UpdateByUUID(ctx context.Context, uid string, authorID int64, params UpdatePostParams) (domain.Post, error) {
	if len(params.AttachmentUIDs) > 0 {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return domain.Post{}, err
		}
		defer tx.Rollback(ctx)
		post, err := scanPost(tx.QueryRow(ctx, updatePostByUUIDQuery, nullableString(params.PostText), uid, authorID))
		if err != nil {
			return domain.Post{}, normalizePostError(err)
		}
		if _, err = claimAttachments(ctx, tx, "post", post.ID, params.AttachmentOwnerID, params.AttachmentUIDs); err != nil {
			return domain.Post{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return domain.Post{}, err
		}
		posts := []domain.Post{post}
		if err = r.attachPostAuthors(ctx, posts); err != nil {
			return domain.Post{}, err
		}
		return posts[0], nil
	}

	post, err := scanPost(r.pool.QueryRow(ctx, updatePostByUUIDQuery, nullableString(params.PostText), uid, authorID))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	posts := []domain.Post{post}
	if err := r.attachPostAuthors(ctx, posts); err != nil {
		return domain.Post{}, err
	}
	return posts[0], nil
}

// DeleteByUUID помечает пост текущего пользователя удалённым напрямую по UUID
func (r *PostRepository) DeleteByUUID(ctx context.Context, uid string, authorID int64) error {
	command, err := r.pool.Exec(ctx, deletePostByUUIDQuery, uid, authorID)
	if err != nil {
		return err
	}
	if command.RowsAffected() == 0 {
		return ErrPostNotFound
	}
	return nil
}

// UpdateCommunityPostByUUID изменяет пост сообщества по UUID
func (r *PostRepository) UpdateCommunityPostByUUID(ctx context.Context, uid string, communityID int64, params UpdatePostParams) (domain.Post, error) {
	if len(params.AttachmentUIDs) > 0 {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return domain.Post{}, err
		}
		defer tx.Rollback(ctx)
		post, err := scanPost(tx.QueryRow(ctx, updateCommunityPostByUUIDQuery, nullableString(params.PostText), uid, communityID))
		if err != nil {
			return domain.Post{}, normalizePostError(err)
		}
		if _, err = claimAttachments(ctx, tx, "post", post.ID, params.AttachmentOwnerID, params.AttachmentUIDs); err != nil {
			return domain.Post{}, err
		}
		if err = tx.Commit(ctx); err != nil {
			return domain.Post{}, err
		}
		return post, nil
	}

	post, err := scanPost(r.pool.QueryRow(ctx, updateCommunityPostByUUIDQuery, nullableString(params.PostText), uid, communityID))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	return post, nil
}

// DeleteCommunityPostByUUID мягко удаляет пост сообщества
func (r *PostRepository) DeleteCommunityPostByUUID(ctx context.Context, uid string, communityID int64) error {
	result, err := r.pool.Exec(ctx, deleteCommunityPostByUUIDQuery, uid, communityID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrPostNotFound
	}
	return nil
}

// ReadCommunityPostsByUID возвращает страницу публикаций по UUID сообщества
func (r *PostRepository) ReadCommunityPostsByUID(ctx context.Context, communityUID, cursorUID string, limit int) ([]domain.Post, string, bool, error) {
	if r.communities == nil {
		return nil, "", false, ErrCommunityServiceUnavailable
	}
	communityID, err := r.communities.CommunityIDByUID(ctx, communityUID)
	if err != nil {
		return nil, "", false, err
	}
	limit = normalizeLimit(limit, 10)
	rows, err := r.pool.Query(ctx, readCommunityPostsQuery, communityID, cursorUID, limit+1)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	items := make([]domain.Post, 0, limit+1)
	for rows.Next() {
		item, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, "", false, scanErr
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	var next string
	if len(items) > 0 {
		next = items[len(items)-1].UID
	}
	items = r.attachAvailablePostAuthors(ctx, items)
	return items, next, more, nil
}

// ReadPostParents возвращает исходные посты для всех цепочек репостов переданной страницы.
func (r *PostRepository) ReadPostParents(ctx context.Context, posts []domain.Post) ([]domain.Post, error) {
	ids := make([]int64, 0)
	seen := make(map[int64]struct{})
	for _, post := range posts {
		if post.RepostFrom == nil {
			continue
		}
		if _, exists := seen[*post.RepostFrom]; exists {
			continue
		}
		seen[*post.RepostFrom] = struct{}{}
		ids = append(ids, *post.RepostFrom)
	}
	if len(ids) == 0 {
		return []domain.Post{}, nil
	}
	rows, err := r.pool.Query(ctx, readPostParentsQuery, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	parents := make([]domain.Post, 0, len(ids))
	for rows.Next() {
		parent, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		parents = append(parents, parent)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	parents = r.attachAvailablePostAuthors(ctx, parents)
	byID := make(map[int64]string, len(parents))
	for _, parent := range parents {
		byID[parent.ID] = parent.UID
	}
	attachRepostParentUIDs(posts, byID)
	attachRepostParentUIDs(parents, byID)
	return parents, nil
}

// attachRepostParentUIDs добавляет публичные UUID родителей к постам по их внутренним идентификаторам.
func attachRepostParentUIDs(posts []domain.Post, parents map[int64]string) {
	for index := range posts {
		if posts[index].RepostFrom == nil {
			continue
		}
		if parentUID, ok := parents[*posts[index].RepostFrom]; ok {
			posts[index].RepostFromUID = &parentUID
		}
	}
}

// ReadSuggestedCommunityPosts возвращает предложенные посты, ожидающие решения администрации.
func (r *PostRepository) ReadSuggestedCommunityPosts(ctx context.Context, communityID int64, cursorUID string, limit int) ([]domain.Post, string, bool, error) {
	limit = normalizeLimit(limit, 10)
	rows, err := r.pool.Query(ctx, readSuggestedCommunityPostsQuery, communityID, cursorUID, limit+1)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	posts := make([]domain.Post, 0, limit+1)
	for rows.Next() {
		post, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, "", false, scanErr
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	hasMore := len(posts) > limit
	if hasMore {
		posts = posts[:limit]
	}
	nextCursor := ""
	if len(posts) > 0 {
		nextCursor = posts[len(posts)-1].UID
	}
	posts = r.attachAvailablePostAuthors(ctx, posts)
	return posts, nextCursor, hasMore, nil
}

// ApproveSuggestedCommunityPost делает предложенную публикацию видимой в ленте сообщества.
func (r *PostRepository) ApproveSuggestedCommunityPost(ctx context.Context, postUID string, communityID int64) (domain.Post, error) {
	post, err := scanPost(r.pool.QueryRow(ctx, approveSuggestedCommunityPostQuery, postUID, communityID))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	posts := []domain.Post{post}
	if err := r.attachPostAuthors(ctx, posts); err != nil {
		return domain.Post{}, err
	}
	return posts[0], nil
}

// RejectSuggestedCommunityPost мягко удаляет предложенную публикацию без возможности просмотра.
func (r *PostRepository) RejectSuggestedCommunityPost(ctx context.Context, postUID string, communityID int64) error {
	result, err := r.pool.Exec(ctx, rejectSuggestedCommunityPostQuery, postUID, communityID)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrPostNotFound
	}
	return nil
}

// AttachLikeStats загружает состояние лайка текущего пользователя для публикаций.
func (r *PostRepository) AttachLikeStats(ctx context.Context, posts []domain.Post, viewerID int64) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(posts))
	indexes := make(map[int64][]int, len(posts))
	for i := range posts {
		posts[i].IsLikedByMe = false
		ids = append(ids, posts[i].ID)
		indexes[posts[i].ID] = append(indexes[posts[i].ID], i)
	}
	if viewerID == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, postLikeSummaryQuery, ids, viewerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		for _, i := range indexes[id] {
			posts[i].IsLikedByMe = true
		}
	}
	return rows.Err()
}

// AttachRepostStats загружает состояние репоста текущего пользователя.
func (r *PostRepository) AttachRepostStats(ctx context.Context, posts []domain.Post, viewerID int64) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(posts))
	indexes := make(map[int64][]int, len(posts))
	for i := range posts {
		posts[i].IsRepostedByMe = false
		ids = append(ids, posts[i].ID)
		indexes[posts[i].ID] = append(indexes[posts[i].ID], i)
	}
	if viewerID == 0 {
		return nil
	}
	rows, err := r.pool.Query(ctx, postRepostSummaryQuery, ids, viewerID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		for _, i := range indexes[id] {
			posts[i].IsRepostedByMe = true
		}
	}
	return rows.Err()
}

// LikeByUUID ставит лайк посту  (повторный вызов не создаёт второй активный лайк, а убирает delete at)
func (r *PostRepository) LikeByUUID(ctx context.Context, profileID int64, postUID string) error {
	var likeID int64
	if err := r.pool.QueryRow(ctx, likePostByUUIDQuery, profileID, postUID).Scan(&likeID); err != nil {
		return normalizePostError(err)
	}
	return nil
}

// UnlikeByUUID снимает лайк текущего пользователя с поста
func (r *PostRepository) UnlikeByUUID(ctx context.Context, profileID int64, postUID string) error {
	result, err := r.pool.Exec(ctx, removePostLikeByUUIDQuery, profileID, postUID)
	if err != nil {
		return err
	}
	if result.RowsAffected() > 0 {
		return nil
	}
	var postID int64
	if err := r.pool.QueryRow(ctx, readPostIDByUUIDQuery, postUID).Scan(&postID); err != nil {
		return normalizePostError(err)
	}
	return nil
}

// ListPostFriendLikers возвращает друзей, лайкнувших пост
func (r *PostRepository) ListPostFriendLikers(ctx context.Context, viewerID int64, postUID, cursorUID string, limit int) (domain.PostLikersResponse, error) {
	if r.profiles == nil {
		return domain.PostLikersResponse{}, ErrProfileServiceUnavailable
	}
	limit = normalizeLimit(limit, 50)
	var cursorID int64
	if cursorUID != "" {
		var err error
		cursorID, err = r.profiles.GetProfileIDByUID(ctx, cursorUID)
		if err != nil {
			return domain.PostLikersResponse{}, err
		}
	}
	rows, err := r.pool.Query(ctx, listPostFriendLikersQuery, postUID, viewerID, cursorID, limit+1)
	if err != nil {
		return domain.PostLikersResponse{}, err
	}
	profileIDs := make([]int64, 0, limit+1)
	for rows.Next() {
		var profileID int64
		if err := rows.Scan(&profileID); err != nil {
			rows.Close()
			return domain.PostLikersResponse{}, err
		}
		profileIDs = append(profileIDs, profileID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return domain.PostLikersResponse{}, err
	}
	rows.Close()

	if len(profileIDs) == 0 {
		var postID int64
		if err := r.pool.QueryRow(ctx, readPostIDByUUIDQuery, postUID).Scan(&postID); err != nil {
			return domain.PostLikersResponse{}, normalizePostError(err)
		}
	}
	hasMore := len(profileIDs) > limit
	if hasMore {
		profileIDs = profileIDs[:limit]
	}
	preview := ""
	if viewer, ok := domain.PrivacyViewerFromContext(ctx); ok {
		preview = viewer.Preview
	}
	profiles, err := r.profiles.GetVisibleProfilesByIDs(ctx, profileIDs, viewerID, preview)
	if err != nil {
		return domain.PostLikersResponse{}, err
	}
	byID := make(map[int64]domain.VisibleProfile, len(profiles))
	for _, visible := range profiles {
		byID[visible.Profile.ID] = visible
	}
	shortProfiles := make([]domain.ShortProfile, 0, len(profileIDs))
	for _, profileID := range profileIDs {
		visible, ok := byID[profileID]
		if !ok {
			continue
		}
		profile := visible.Profile
		var avatarURL *string
		if len(profile.AvatarURLs) > 0 && profile.AvatarURLs[0] != "" {
			avatarURL = &profile.AvatarURLs[0]
		}
		shortProfiles = append(shortProfiles, domain.ShortProfile{
			ID: profile.ID, UID: profile.UID, Nickname: profile.Nickname,
			ProfileName: profile.ProfileName, Surname: profile.Surname,
			Patronymic: profile.Patronymic, AvatarURL: avatarURL, InteractionDisabled: visible.InteractionDisabled, BlockedByMe: visible.BlockedByMe,
		})
	}
	var nextCursor string
	if len(shortProfiles) > 0 {
		nextCursor = shortProfiles[len(shortProfiles)-1].UID
	}
	return domain.PostLikersResponse{
		PostUID: postUID, Profiles: shortProfiles, Cursor: cursorUID,
		Limit: limit, HasMore: hasMore, NextCursor: nextCursor,
	}, nil
}

// ReadProfilePostsByUUID получает внутренний ID профиля через User service и возвращает страницу постов по UUID
func (r *PostRepository) ReadProfilePostsByUUID(ctx context.Context, profileUID, cursorUID string, limit int) ([]domain.Post, string, bool, error) {
	if r.profiles == nil {
		return nil, "", false, ErrProfileServiceUnavailable
	}
	profileID, err := r.profiles.GetProfileIDByUID(ctx, profileUID)
	if err != nil {
		return nil, "", false, err
	}
	limit = normalizeLimit(limit, 10)
	rows, err := r.pool.Query(ctx, readProfilePostsByUUIDQuery, profileID, cursorUID, limit+1)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	posts := make([]domain.Post, 0, limit)
	for rows.Next() {
		post, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, "", false, scanErr
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	hasMore := len(posts) > limit
	if hasMore {
		posts = posts[:limit]
	}
	var nextUID string
	if len(posts) > 0 {
		nextUID = posts[len(posts)-1].UID
	}
	posts = r.attachAvailablePostAuthors(ctx, posts)
	return posts, nextUID, hasMore, nil
}

// ReadFeedPostsByUUID возвращает ленту
func (r *PostRepository) ReadFeedPostsByUUID(ctx context.Context, cursorUID string, limit int) ([]domain.Post, string, bool, error) {
	limit = normalizeLimit(limit, 100)
	rows, err := r.pool.Query(ctx, readFeedPostsByUUIDQuery, cursorUID, limit+1)
	if err != nil {
		return nil, "", false, err
	}
	defer rows.Close()
	posts := make([]domain.Post, 0, limit)
	for rows.Next() {
		post, scanErr := scanPost(rows)
		if scanErr != nil {
			return nil, "", false, scanErr
		}
		posts = append(posts, post)
	}
	if err := rows.Err(); err != nil {
		return nil, "", false, err
	}
	hasMore := len(posts) > limit
	if hasMore {
		posts = posts[:limit]
	}
	var nextUID string
	if len(posts) > 0 {
		nextUID = posts[len(posts)-1].UID
	}
	posts = r.attachAvailablePostAuthors(ctx, posts)
	return posts, nextUID, hasMore, nil
}

// ReadProfilePosts возвращает посты профиля с курсорной пагинацией
// limit - количесво постов
// cursor — ID последнего отданного поста
// cursor = 0 — первая страница cursor станет самым новым постом
func (r *PostRepository) ReadProfilePosts(
	ctx context.Context,
	id int64,
	cursor int64,
	limit int,
) ([]domain.Post, int64, bool, error) {
	if id < 1 {
		return nil, 0, false, ErrProfileNotFound
	}

	const readPostQuery = `
		SELECT ` + postColumns + `
		FROM post
		WHERE post.author_profile_id = $1
			AND post.deleted_at IS NULL
			AND ($2 = 0 OR post.id < $2)
		ORDER BY post.id DESC
		LIMIT $3`

	cursor = normalizeCursor(cursor)
	limit = normalizeLimit(limit, 10)

	queryLimit := limit + 1

	rows, err := r.pool.Query(ctx, readPostQuery, id, cursor, queryLimit)
	if err != nil {
		return nil, 0, false, err
	}
	defer rows.Close()

	result := make([]domain.Post, 0, limit)

	for rows.Next() {
		post, err := scanPost(rows)
		if err != nil {
			return nil, 0, false, err
		}

		result = append(result, post)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}

	result, nextCursor, hasMore := paginatePosts(result, limit)
	result = r.attachAvailablePostAuthors(ctx, result)

	return result, nextCursor, hasMore, nil
}

// ReadRelationshipPosts возвращает посты пользователей,
// с которыми у профиля есть подтверждённая связь
// relationshipTypes — типы связей для фильтрации
// Пустой список означает любой тип связи
// limit - количесво постов
// cursor — ID последнего отданного поста
// cursor = 0 — первая страница cursor станет самым новым постом
func (r *PostRepository) ReadRelationshipPosts(
	ctx context.Context,
	profileID int64,
	cursor int64,
	limit int,
	relationshipTypes []string,
) ([]domain.Post, int64, bool, error) {
	if profileID < 1 {
		return nil, 0, false, ErrProfileNotFound
	}

	const readRelationshipPostsQuery = `
		SELECT ` + postColumns + `
		FROM post
		WHERE post.deleted_at IS NULL
			AND ($2 = 0 OR post.id < $2)
			AND EXISTS (
				SELECT 1
				FROM profile_relationship pr
				WHERE pr.deleted_at IS NULL
					AND pr.relationships_status = 'accepted'
					AND (
						(pr.profile_id_master = $1
							AND pr.profile_id_slave = post.author_profile_id)
						OR
						(pr.profile_id_slave = $1
							AND pr.profile_id_master = post.author_profile_id)
					)
					AND (
						cardinality($4::text[]) = 0
						OR pr.relationships_type = ANY($4::text[])
					)
			)
		ORDER BY post.id DESC
		LIMIT $3`

	cursor = normalizeCursor(cursor)
	limit = normalizeLimit(limit, 100)

	if relationshipTypes == nil {
		relationshipTypes = []string{}
	}

	queryLimit := limit + 1

	rows, err := r.pool.Query(
		ctx,
		readRelationshipPostsQuery,
		profileID,
		cursor,
		queryLimit,
		relationshipTypes,
	)
	if err != nil {
		return nil, 0, false, err
	}
	defer rows.Close()

	result := make([]domain.Post, 0, queryLimit)

	for rows.Next() {
		post, err := scanPost(rows)
		if err != nil {
			return nil, 0, false, err
		}

		result = append(result, post)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}

	result, nextCursor, hasMore := paginatePosts(result, limit)
	result = r.attachAvailablePostAuthors(ctx, result)

	return result, nextCursor, hasMore, nil
}

// ReadFeedPosts возвращает посты в хронологическом порядке
// limit - количесво постов
// cursor — ID последнего отданного поста
// cursor = 0 — первая страница cursor станет самым новым постом
func (r *PostRepository) ReadFeedPosts(
	ctx context.Context,
	cursor int64,
	limit int,
) ([]domain.Post, int64, bool, error) {
	cursor = normalizeCursor(cursor)
	limit = normalizeLimit(limit, 100)

	const readFeedPostsQuery = `
		SELECT ` + postColumns + `
		FROM post
		WHERE post.deleted_at IS NULL
			AND ($1 = 0 OR post.id < $1)
		ORDER BY post.id DESC
		LIMIT $2`

	queryLimit := limit + 1

	rows, err := r.pool.Query(
		ctx,
		readFeedPostsQuery,
		cursor,
		queryLimit,
	)
	if err != nil {
		return nil, 0, false, err
	}
	defer rows.Close()

	result := make([]domain.Post, 0, queryLimit)

	for rows.Next() {
		post, err := scanPost(rows)
		if err != nil {
			return nil, 0, false, err
		}

		result = append(result, post)
	}

	if err := rows.Err(); err != nil {
		return nil, 0, false, err
	}

	result, nextCursor, hasMore := paginatePosts(result, limit)
	result = r.attachAvailablePostAuthors(ctx, result)

	return result, nextCursor, hasMore, nil
}

// Update изменяет переданные поля активного поста
func (r *PostRepository) Update(
	ctx context.Context,
	id int64,
	params UpdatePostParams,
) (domain.Post, error) {

	sets := make([]string, 0, 1)
	args := make([]any, 0, 2)

	const updatePostQuery = `
		UPDATE post SET %s
		WHERE id = $%d
			AND deleted_at IS NULL
		RETURNING ` + postReturningColumns

	add := func(column string, value any) {
		args = append(args, value)
		sets = append(
			sets,
			fmt.Sprintf("%s = $%d", column, len(args)),
		)
	}

	if params.PostText != nil {
		add("post_text", nullableString(params.PostText))
	}

	if len(sets) == 0 {
		return r.ReadByID(ctx, id)
	}

	sets = append(sets, "updated_at = NOW()")

	args = append(args, id)

	query := fmt.Sprintf(
		updatePostQuery,
		strings.Join(sets, ", "),
		len(args),
	)

	post, err := scanPost(r.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return domain.Post{}, normalizePostError(err)
	}
	posts := []domain.Post{post}
	if err := r.attachPostAuthors(ctx, posts); err != nil {
		return domain.Post{}, err
	}
	return posts[0], nil
}

// Delete помечает пост удалённым (soft delete)
func (r *PostRepository) Delete(
	ctx context.Context,
	id int64,
) error {

	const postDeleteQuery = `
		UPDATE post
		SET deleted_at = NOW()
		WHERE id = $1
		AND deleted_at IS NULL`

	command, err := r.pool.Exec(
		ctx,
		postDeleteQuery,
		id,
	)
	if err != nil {
		return err
	}

	if command.RowsAffected() == 0 {
		return ErrPostNotFound
	}

	return nil
}

// scanPost сериализует ответ базы в domain.Post
func scanPost(row rowScanner) (domain.Post, error) {
	var (
		id                                      int64
		uid                                     pgtype.UUID
		post_text                               pgtype.Text
		author_profile_id                       pgtype.Int8
		author_community_id                     pgtype.Int8
		repost_from                             pgtype.Int8
		createdAt                               pgtype.Timestamptz
		updatedAt                               pgtype.Timestamptz
		deletedAt                               pgtype.Timestamptz
		likesCount, commentsCount, repostsCount int64
	)

	dest := []any{
		&id,
		&uid,
		&post_text,
		&author_profile_id,
		&author_community_id,
		&repost_from,
		&createdAt,
		&updatedAt,
		&deletedAt,
		&likesCount, &commentsCount, &repostsCount,
	}

	if err := row.Scan(dest...); err != nil {
		return domain.Post{}, err
	}

	post := domain.Post{
		ID:                id,
		UID:               uuidString(uid),
		PostText:          textPointer(post_text),
		AuthorProfileID:   int64Pointer(author_profile_id),
		AuthorCommunityID: int64Pointer(author_community_id),
		RepostFrom:        int64Pointer(repost_from),
		CreatedAt:         createdAt.Time,
		UpdatedAt:         timestampPointer(updatedAt),
		DeletedAt:         timestampPointer(deletedAt),
		LikesCount:        likesCount, CommentsCount: commentsCount, RepostsCount: repostsCount,
	}

	return post, nil
}

// attachPostAuthors получает авторов пакетно через сервисы пользователей и сообществ.
func (r *PostRepository) attachPostAuthors(ctx context.Context, posts []domain.Post) error {
	profileIDs := make([]int64, 0, len(posts))
	seen := make(map[int64]struct{}, len(posts))
	communityIDs := make([]int64, 0, len(posts))
	communitySeen := make(map[int64]struct{}, len(posts))
	for _, post := range posts {
		if post.AuthorProfileID != nil {
			if _, ok := seen[*post.AuthorProfileID]; !ok {
				seen[*post.AuthorProfileID] = struct{}{}
				profileIDs = append(profileIDs, *post.AuthorProfileID)
			}
		}
		if post.AuthorCommunityID != nil {
			if _, ok := communitySeen[*post.AuthorCommunityID]; !ok {
				communitySeen[*post.AuthorCommunityID] = struct{}{}
				communityIDs = append(communityIDs, *post.AuthorCommunityID)
			}
		}
	}
	profileAuthors := make(map[int64]domain.Author, len(profileIDs))
	profileUIDs := make(map[int64]string, len(profileIDs))
	var profileErr error
	if len(profileIDs) > 0 {
		if r.profiles == nil {
			profileErr = ErrProfileServiceUnavailable
		} else {
			var profiles []domain.Profile
			hiddenNames := map[int64]bool{}
			var err error
			viewer, isPublic := domain.PrivacyViewerFromContext(ctx)
			if isPublic {
				var visible []domain.VisibleProfile
				visible, err = r.profiles.GetVisibleProfilesByIDs(ctx, profileIDs, viewer.ID, viewer.Preview)
				for _, item := range visible {
					profiles = append(profiles, item.Profile)
					hiddenNames[item.Profile.ID] = item.ProfileNameHidden || item.SurnameHidden
				}
			} else {
				profiles, err = r.profiles.GetProfilesByIDs(ctx, profileIDs)
			}
			if err != nil {
				profileErr = err
			} else {
				for _, profile := range profiles {
					name := strings.TrimSpace(strings.TrimSpace(derefString(profile.ProfileName)) + " " + strings.TrimSpace(derefString(profile.Surname)))
					if name == "" || hiddenNames[profile.ID] {
						name = profile.Nickname
					}
					var avatarURL string
					if len(profile.AvatarURLs) > 0 {
						avatarURL = profile.AvatarURLs[0]
					}
					profileAuthors[profile.ID] = domain.Author{Name: name, AvatarURL: avatarURL, Type: domain.AuthorProfile}
					profileUIDs[profile.ID] = profile.UID
				}
			}
		}
	}
	communityAuthors := make(map[int64]domain.Author, len(communityIDs))
	communityUIDs := make(map[int64]string, len(communityIDs))
	var communityErr error
	if len(communityIDs) > 0 {
		if r.communities == nil {
			communityErr = ErrCommunityServiceUnavailable
		} else {
			communities, err := r.communities.GetCommunitiesByIDs(ctx, communityIDs)
			if err != nil {
				communityErr = err
			} else {
				for _, community := range communities {
					communityAuthors[community.ID] = domain.Author{Name: community.Name, AvatarURL: derefString(community.AvatarURL), Type: domain.AuthorCommunity}
					communityUIDs[community.ID] = community.UID
				}
			}
		}
	}
	for index := range posts {
		if posts[index].AuthorCommunityID != nil {
			id := *posts[index].AuthorCommunityID
			if author, ok := communityAuthors[id]; ok {
				posts[index].Author = author
				if uid := communityUIDs[id]; uid != "" {
					posts[index].AuthorCommunityUID = &uid
				}
			}
			continue
		}
		if posts[index].AuthorProfileID == nil {
			continue
		}
		id := *posts[index].AuthorProfileID
		if author, ok := profileAuthors[id]; ok {
			posts[index].Author = author
			if uid := profileUIDs[id]; uid != "" {
				posts[index].AuthorProfileUID = &uid
			}
		}
	}
	return errors.Join(profileErr, communityErr)
}

// attachAvailablePostAuthors исключает публикации без доступных данных автора,
// сохраняя остальные публикации при частичной недоступности зависимого сервиса.
func (r *PostRepository) attachAvailablePostAuthors(ctx context.Context, posts []domain.Post) []domain.Post {
	if len(posts) == 0 {
		return posts
	}

	err := r.attachPostAuthors(ctx, posts)
	available := make([]domain.Post, 0, len(posts))
	for _, post := range posts {
		if post.Author.Type == domain.AuthorProfile || post.Author.Type == domain.AuthorCommunity {
			available = append(available, post)
		}
	}
	if err != nil || len(available) != len(posts) {
		logging.Logger().Warn("post author enrichment degraded",
			zap.Error(err),
			zap.Int("requested_posts", len(posts)),
			zap.Int("returned_posts", len(available)),
		)
	}
	return available
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func normalizePostError(err error) error {
	if privateError(err) {
		return ErrPrivate
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPostNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "post_active_profile_repost_unique" {
		return ErrPostAlreadyReposted
	}
	return err
}

// paginatePosts обрабатывает результат курсорной пагинации
func paginatePosts(
	posts []domain.Post,
	limit int,
) ([]domain.Post, int64, bool) {
	hasMore := len(posts) > limit

	if hasMore {
		posts = posts[:limit]
	}

	var nextCursor int64
	if len(posts) > 0 {
		nextCursor = posts[len(posts)-1].ID
	}

	return posts, nextCursor, hasMore
}
