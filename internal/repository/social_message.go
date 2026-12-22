package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
)

const saveSocialPostQuery = `INSERT INTO message(author_id,chat_id,message_text,saved_post_id) SELECT $1,$2,'Публикация',id FROM post WHERE uid=$3 AND deleted_at IS NULL AND (suggestion_status IS NULL OR suggestion_status='approved')`
const editSocialMessageQuery = `UPDATE message m SET message_text=$3, updated_at=now()
            WHERE m.uid=$1 AND m.author_id=$2 AND m.deleted_at IS NULL
            AND m.message_text IS NOT NULL AND m.saved_post_id IS NULL
            AND EXISTS (SELECT FROM chat_profile cp WHERE cp.chat_id=m.chat_id AND cp.profile_id=$2 AND cp.deleted_at IS NULL)
            AND ($4 <> 'note' OR EXISTS (SELECT FROM chat c WHERE c.id=m.chat_id AND c.saved_owner_id=$2))
            RETURNING m.chat_id, (SELECT c.uid FROM chat c WHERE c.id=m.chat_id), m.updated_at`
const deleteSocialMessageQuery = `UPDATE message m SET deleted_at=now()
            WHERE m.uid=$1 AND m.author_id=$2 AND m.deleted_at IS NULL
            AND EXISTS (SELECT FROM chat_profile cp WHERE cp.chat_id=m.chat_id AND cp.profile_id=$2 AND cp.deleted_at IS NULL)
            AND ($3 = 'message' OR EXISTS (SELECT FROM chat c WHERE c.id=m.chat_id AND c.saved_owner_id=$2))
            RETURNING m.chat_id, (SELECT c.uid FROM chat c WHERE c.id=m.chat_id), m.deleted_at`

type SocialMessageRepository struct{ pool dbPool }

func NewSocialMessageRepository(pool dbPool) *SocialMessageRepository {
	return &SocialMessageRepository{pool: pool}
}
func (r *SocialMessageRepository) SavePost(ctx context.Context, id int64, uid string) (bool, error) {
	room, err := NewChatRepository(r.pool).Create(ctx, id, id)
	if err != nil {
		return false, err
	}
	tag, err := r.pool.Exec(ctx, saveSocialPostQuery, id, room.ID, uid)
	return tag.RowsAffected() == 1, err
}
func (r *SocialMessageRepository) Edit(ctx context.Context, id int64, uid, text, target string) (domain.SocialMessageChange, error) {
	var change domain.SocialMessageChange
	err := r.pool.QueryRow(ctx, editSocialMessageQuery, uid, id, text, target).Scan(&change.ChatID, &change.ChatUID, &change.ChangedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return change, domain.ErrSocialMessageNotFound
	}
	return change, err
}
func (r *SocialMessageRepository) Delete(ctx context.Context, id int64, uid, target string) (domain.SocialMessageChange, error) {
	var change domain.SocialMessageChange
	err := r.pool.QueryRow(ctx, deleteSocialMessageQuery, uid, id, target).Scan(&change.ChatID, &change.ChatUID, &change.ChangedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return change, domain.ErrSocialMessageNotFound
	}
	return change, err
}
