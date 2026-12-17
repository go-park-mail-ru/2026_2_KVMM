package social

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	"strings"
	"time"
)

func (s *Service) safety(ctx context.Context, id int64, o *options, in input) error {
	if !helpers.IsUUID(in.ID) || in.Action != "block" {
		return invalid
	}
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var peer int64
	switch in.Target {
	case "match":
		m, err := readMatch(ctx, tx, in.ID, id, false)
		if err != nil {
			return err
		}
		peer = m.Peer
	case "profile":
		if e = tx.QueryRow(ctx, "SELECT id FROM profile WHERE uid=$1 AND deleted_at IS NULL", in.ID).Scan(&peer); e != nil {
			return e
		}
	default:
		return invalid
	}
	if peer == id || peer == 0 {
		return invalid
	}
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(79754,13)"); e != nil {
		return e
	}
	if e = cancelPair(ctx, tx, id, peer, o); e != nil {
		return e
	}
	for _, prefix := range []string{"profile-relationship", "private-chat"} {
		key := fmt.Sprintf("%s:%d:%d", prefix, min(id, peer), max(id, peer))
		if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key); e != nil {
			return e
		}
	}
	if _, e = tx.Exec(ctx, "INSERT INTO profile_block VALUES($1,$2) ON CONFLICT DO NOTHING", id, peer); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, "UPDATE profile_relationship SET deleted_at=now(),relationships_status='canceled',updated_at=now() WHERE (profile_id_master,profile_id_slave) IN (($1,$2),($2,$1)) AND deleted_at IS NULL", id, peer); e != nil {
		return e
	}
	return tx.Commit(ctx)
}

func (s *Service) note(ctx context.Context, id int64, in input) error {
	if !helpers.IsUUID(in.ID) {
		return invalid
	}
	switch in.Action {
	case "save":
		room, err := repository.NewChatRepository(s.db).Create(ctx, id, id)
		if err != nil {
			return err
		}
		tag, err := s.db.Exec(ctx, "INSERT INTO message(author_id,chat_id,message_text,saved_post_id) SELECT $1,$2,'Публикация',id FROM post WHERE uid=$3 AND deleted_at IS NULL AND (suggestion_status IS NULL OR suggestion_status='approved')", id, room.ID, in.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return forbidden
		}
		return nil
	case "edit":
		text := strings.TrimSpace(in.Text)
		if text == "" || len([]rune(text)) > 256 {
			return invalid
		}
		if in.Target != "" && in.Target != "note" && in.Target != "message" {
			return invalid
		}
		var chatID int64
		var chatUID string
		var updatedAt time.Time
		err := s.db.QueryRow(ctx, `UPDATE message m SET message_text=$3, updated_at=now()
            WHERE m.uid=$1 AND m.author_id=$2 AND m.deleted_at IS NULL
            AND m.message_text IS NOT NULL AND m.saved_post_id IS NULL
            AND EXISTS (SELECT FROM chat_profile cp WHERE cp.chat_id=m.chat_id AND cp.profile_id=$2 AND cp.deleted_at IS NULL)
            AND ($4 <> 'note' OR EXISTS (SELECT FROM chat c WHERE c.id=m.chat_id AND c.saved_owner_id=$2))
            RETURNING m.chat_id, (SELECT c.uid FROM chat c WHERE c.id=m.chat_id), m.updated_at`, in.ID, id, text, in.Target).Scan(&chatID, &chatUID, &updatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return forbidden
		}
		if err != nil {
			return err
		}
		if s.messageEdited != nil {
			s.messageEdited(chatID, chatUID, in.ID, text, updatedAt)
		}
		return nil
	case "delete":
		if in.Target != "" && in.Target != "note" && in.Target != "message" {
			return invalid
		}
		var chatID int64
		var chatUID string
		var deletedAt time.Time
		err := s.db.QueryRow(ctx, `UPDATE message m SET deleted_at=now()
            WHERE m.uid=$1 AND m.author_id=$2 AND m.deleted_at IS NULL
            AND EXISTS (SELECT FROM chat_profile cp WHERE cp.chat_id=m.chat_id AND cp.profile_id=$2 AND cp.deleted_at IS NULL)
            AND ($3 = 'message' OR EXISTS (SELECT FROM chat c WHERE c.id=m.chat_id AND c.saved_owner_id=$2))
            RETURNING m.chat_id, (SELECT c.uid FROM chat c WHERE c.id=m.chat_id), m.deleted_at`, in.ID, id, in.Target).Scan(&chatID, &chatUID, &deletedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return forbidden
		}
		if err != nil {
			return err
		}
		if s.messageDeleted != nil {
			s.messageDeleted(chatID, chatUID, in.ID, deletedAt)
		}
		return nil
	default:
		return invalid
	}
}
