package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/socialprivacy"
)

var (
	ErrInterestLimit    = domain.ErrInterestLimit
	ErrInterestNotFound = domain.ErrInterestNotFound
	ErrInterestConflict = domain.ErrInterestConflict
)

const interestLockQuery = `
	SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`

const interestProfileExistsQuery = `
	SELECT EXISTS (
		SELECT 1
		FROM profile
		WHERE id = $1
			AND deleted_at IS NULL
	)`

const interestCountQuery = `
	SELECT COUNT(*)
	FROM profile_interest
	WHERE profile_id = $1
		AND deleted_at IS NULL`

const createInterestQuery = `
	INSERT INTO profile_interest (profile_id, interest_name)
	VALUES ($1, $2)
	RETURNING uid, interest_name, created_at`

const listInterestsProfileQuery = `
	SELECT id
	FROM profile
	WHERE uid = $1::uuid
		AND deleted_at IS NULL`

const listInterestsQuery = `
	SELECT uid, interest_name, created_at
	FROM profile_interest
	WHERE profile_id = $1
		AND deleted_at IS NULL
	ORDER BY created_at DESC, id DESC`

const deleteInterestQuery = `
	UPDATE profile_interest
	SET deleted_at = CURRENT_TIMESTAMP
	WHERE profile_id = $1
		AND uid = $2::uuid
		AND deleted_at IS NULL`

// InterestRepository выполняет операции с интересами пользователей.
type InterestRepository struct {
	pool dbPool
}

// NewInterestRepository создаёт репозиторий интересов.
func NewInterestRepository(pool dbPool) *InterestRepository {
	return &InterestRepository{pool: pool}
}

// Create добавляет интерес профилю при соблюдении лимита активных интересов.
func (r *InterestRepository) Create(ctx context.Context, profileID int64, name string) (domain.Interest, error) {
	if profileID <= 0 {
		return domain.Interest{}, ErrProfileNotFound
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Interest{}, err
	}
	defer tx.Rollback(ctx)

	lockKey := fmt.Sprintf("profile-interest:%d", profileID)
	if _, err = tx.Exec(ctx, interestLockQuery, lockKey); err != nil {
		return domain.Interest{}, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, interestProfileExistsQuery, profileID).Scan(&exists); err != nil {
		return domain.Interest{}, err
	}
	if !exists {
		return domain.Interest{}, ErrProfileNotFound
	}
	var count int
	if err = tx.QueryRow(ctx, interestCountQuery, profileID).Scan(&count); err != nil {
		return domain.Interest{}, err
	}
	if count >= domain.MaxProfileInterests {
		return domain.Interest{}, ErrInterestLimit
	}

	var uid pgtype.UUID
	var interest domain.Interest
	if err = tx.QueryRow(ctx, createInterestQuery, profileID, strings.TrimSpace(name)).Scan(&uid, &interest.Name, &interest.CreatedAt); err != nil {
		return domain.Interest{}, normalizeInterestError(err)
	}
	if err = tx.Commit(ctx); err != nil {
		return domain.Interest{}, err
	}
	interest.UID = uuidString(uid)
	return interest, nil
}

// List возвращает активные интересы профиля по его публичному UUID.
func (r *InterestRepository) List(ctx context.Context, profileUID string) (domain.ProfileInterestsResponse, error) {
	var profileID int64
	if err := r.pool.QueryRow(ctx, listInterestsProfileQuery, strings.TrimSpace(profileUID)).Scan(&profileID); err != nil {
		return domain.ProfileInterestsResponse{}, normalizeProfileError(err)
	}
	rows, err := r.pool.Query(ctx, listInterestsQuery, profileID)
	if err != nil {
		return domain.ProfileInterestsResponse{}, err
	}
	defer rows.Close()

	response := domain.ProfileInterestsResponse{ProfileUID: profileUID, Interests: make([]domain.Interest, 0)}
	for rows.Next() {
		var uid pgtype.UUID
		var interest domain.Interest
		if err = rows.Scan(&uid, &interest.Name, &interest.CreatedAt); err != nil {
			return domain.ProfileInterestsResponse{}, err
		}
		interest.UID = uuidString(uid)
		response.Interests = append(response.Interests, interest)
	}
	if err = rows.Err(); err != nil {
		return domain.ProfileInterestsResponse{}, err
	}
	return response, nil
}

// ListVisible возвращает интересы только если они доступны зрителю.
func (r *InterestRepository) ListVisible(ctx context.Context, profileUID string, viewer int64, preview string) (domain.ProfileInterestsResponse, error) {
	result, err := r.List(ctx, profileUID)
	if err != nil {
		return domain.ProfileInterestsResponse{}, err
	}
	allowed, err := socialprivacy.New(NewSocialPrivacyRepository(r.pool)).CanView(ctx, viewer, profileUID, preview, "interests")
	if err != nil {
		return domain.ProfileInterestsResponse{}, err
	}
	if !allowed {
		result.Interests = []domain.Interest{}
	}
	return result, nil
}

// Delete мягко удаляет интерес, если он принадлежит текущему профилю.
func (r *InterestRepository) Delete(ctx context.Context, profileID int64, interestUID string) error {
	result, err := r.pool.Exec(ctx, deleteInterestQuery, profileID, strings.TrimSpace(interestUID))
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return ErrInterestNotFound
	}
	return nil
}

// normalizeInterestError приводит ошибки ограничений PostgreSQL к ошибкам предметной области.
func normalizeInterestError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrInterestConflict
	}
	return err
}
