package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrCommunityTopicLimit    = errors.New("community topic limit reached")
	ErrCommunityTopicNotFound = errors.New("community topic not found")
	ErrCommunityTopicConflict = errors.New("community topic already exists")
)

const communityTopicLockQuery = `
	SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`

const authorizeCommunityTopicQuery = `
	SELECT c.id
	FROM community c
	WHERE c.uid = $1::uuid
		AND c.deleted_at IS NULL
		AND EXISTS (
			SELECT 1 FROM community_member cm
			WHERE cm.community_id = c.id
				AND cm.profile_id = $2
				AND cm.deleted_at IS NULL
				AND cm.role IN ('owner', 'admin')
		)
	FOR UPDATE OF c`

const countCommunityTopicsQuery = `
	SELECT COUNT(*) FROM community_topic
	WHERE community_id = $1 AND deleted_at IS NULL`

const createCommunityTopicQuery = `
	INSERT INTO community_topic (community_id, topic_name)
	VALUES ($1, $2)
	RETURNING uid, topic_name, created_at`

const listCommunityTopicsQuery = `
	SELECT ct.uid, ct.topic_name, ct.created_at
	FROM community_topic ct
	JOIN community c ON c.id = ct.community_id
	WHERE c.uid = $1::uuid AND c.deleted_at IS NULL AND ct.deleted_at IS NULL
	ORDER BY ct.created_at ASC, ct.id ASC`

const deleteCommunityTopicQuery = `
	UPDATE community_topic SET deleted_at = CURRENT_TIMESTAMP
	WHERE community_id = $1 AND uid = $2::uuid AND deleted_at IS NULL`

// CommunityTopicRepository выполняет операции с тематиками сообществ.
type CommunityTopicRepository struct{ pool dbPool }

// NewCommunityTopicRepository создаёт репозиторий тематик сообществ.
func NewCommunityTopicRepository(pool dbPool) *CommunityTopicRepository {
	return &CommunityTopicRepository{pool: pool}
}

// Create добавляет тематику сообществу при соблюдении лимита.
func (r *CommunityTopicRepository) Create(ctx context.Context, profileID int64, communityUID, name string) (domain.CommunityTopic, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.CommunityTopic{}, err
	}
	defer tx.Rollback(ctx)
	communityID, err := r.authorize(ctx, tx, profileID, communityUID)
	if err != nil {
		return domain.CommunityTopic{}, err
	}
	if _, err = tx.Exec(ctx, communityTopicLockQuery, fmt.Sprintf("community-topic:%d", communityID)); err != nil {
		return domain.CommunityTopic{}, err
	}
	var count int
	if err = tx.QueryRow(ctx, countCommunityTopicsQuery, communityID).Scan(&count); err != nil {
		return domain.CommunityTopic{}, err
	}
	if count >= domain.MaxCommunityTopics {
		return domain.CommunityTopic{}, ErrCommunityTopicLimit
	}
	var uid pgtype.UUID
	var topic domain.CommunityTopic
	if err = tx.QueryRow(ctx, createCommunityTopicQuery, communityID, strings.TrimSpace(name)).Scan(&uid, &topic.Name, &topic.CreatedAt); err != nil {
		return domain.CommunityTopic{}, normalizeCommunityTopicError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.CommunityTopic{}, err
	}
	topic.UID = uuidString(uid)
	return topic, nil
}

// List возвращает публичный список тематик сообщества.
func (r *CommunityTopicRepository) List(ctx context.Context, communityUID string) (domain.CommunityTopicsResponse, error) {
	if _, err := r.communityID(ctx, communityUID); err != nil {
		return domain.CommunityTopicsResponse{}, err
	}
	rows, err := r.pool.Query(ctx, listCommunityTopicsQuery, strings.TrimSpace(communityUID))
	if err != nil {
		return domain.CommunityTopicsResponse{}, err
	}
	defer rows.Close()
	response := domain.CommunityTopicsResponse{CommunityUID: communityUID, Topics: make([]domain.CommunityTopic, 0)}
	for rows.Next() {
		var uid pgtype.UUID
		var topic domain.CommunityTopic
		if err = rows.Scan(&uid, &topic.Name, &topic.CreatedAt); err != nil {
			return domain.CommunityTopicsResponse{}, err
		}
		topic.UID = uuidString(uid)
		response.Topics = append(response.Topics, topic)
	}
	return response, rows.Err()
}

// Delete мягко удаляет тематику, если запрос делает владелец или администратор.
func (r *CommunityTopicRepository) Delete(ctx context.Context, profileID int64, communityUID, topicUID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	communityID, err := r.authorize(ctx, tx, profileID, communityUID)
	if err != nil {
		return err
	}
	result, err := tx.Exec(ctx, deleteCommunityTopicQuery, communityID, strings.TrimSpace(topicUID))
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrCommunityTopicNotFound
	}
	return tx.Commit(ctx)
}

func (r *CommunityTopicRepository) authorize(ctx context.Context, tx pgx.Tx, profileID int64, communityUID string) (int64, error) {
	var communityID int64
	err := tx.QueryRow(ctx, authorizeCommunityTopicQuery, strings.TrimSpace(communityUID), profileID).Scan(&communityID)
	if err == nil {
		return communityID, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, err
	}
	if _, err = r.communityID(ctx, communityUID); err != nil {
		return 0, err
	}
	return 0, ErrCommunityForbidden
}

func (r *CommunityTopicRepository) communityID(ctx context.Context, communityUID string) (int64, error) {
	var id int64
	if err := r.pool.QueryRow(ctx, readCommunityIDByUIDQuery, strings.TrimSpace(communityUID)).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, ErrCommunityNotFound
		}
		return 0, err
	}
	return id, nil
}

func normalizeCommunityTopicError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrCommunityTopicConflict
	}
	return err
}
