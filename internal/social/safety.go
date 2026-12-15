package social

import (
	"context"
	"fmt"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	"strings"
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
	set := "deleted_at=now()"
	args := []any{in.ID, id}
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
		set = "message_text=$3,updated_at=now()"
		args = append(args, text)
	case "delete":
	default:
		return invalid
	}
	tag, e := s.db.Exec(ctx, "UPDATE message m SET "+set+" WHERE uid=$1 AND author_id=$2 AND deleted_at IS NULL AND EXISTS (SELECT FROM chat_profile WHERE chat_id=m.chat_id AND profile_id=$2 AND deleted_at IS NULL) AND EXISTS(SELECT FROM chat WHERE id=m.chat_id AND saved_owner_id=$2)", args...)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return forbidden
	}
	return nil
}
