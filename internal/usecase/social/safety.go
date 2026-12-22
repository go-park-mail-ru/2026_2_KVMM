package social

import (
	"context"
	"errors"
	"fmt"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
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
		if peer, e = tx.ProfileID(ctx, in.ID); e != nil {
			return e
		}
	default:
		return invalid
	}
	if peer == id || peer == 0 {
		return invalid
	}
	if e = tx.LockScheduler(ctx); e != nil {
		return e
	}
	if e = cancelPair(ctx, tx, id, peer, o); e != nil {
		return e
	}
	for _, prefix := range []string{"profile-relationship", "private-chat"} {
		key := fmt.Sprintf("%s:%d:%d", prefix, min(id, peer), max(id, peer))
		if e = tx.LockPair(ctx, key); e != nil {
			return e
		}
	}
	if e = tx.BlockProfile(ctx, id, peer); e != nil {
		return e
	}
	if e = tx.CancelRelationship(ctx, id, peer); e != nil {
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
		saved, err := s.messages.SavePost(ctx, id, in.ID)
		if err != nil {
			return err
		}
		if !saved {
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
		change, err := s.messages.Edit(ctx, id, in.ID, text, in.Target)
		if errors.Is(err, domain.ErrSocialMessageNotFound) {
			return forbidden
		}
		if err != nil {
			return err
		}
		if s.messageEdited != nil {
			s.messageEdited(change.ChatID, change.ChatUID, in.ID, text, change.ChangedAt)
		}
		return nil
	case "delete":
		if in.Target != "" && in.Target != "note" && in.Target != "message" {
			return invalid
		}
		change, err := s.messages.Delete(ctx, id, in.ID, in.Target)
		if errors.Is(err, domain.ErrSocialMessageNotFound) {
			return forbidden
		}
		if err != nil {
			return err
		}
		if s.messageDeleted != nil {
			s.messageDeleted(change.ChatID, change.ChatUID, in.ID, change.ChangedAt)
		}
		return nil
	default:
		return invalid
	}
}
