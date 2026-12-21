package repository

import (
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
)

const (
	findWeeklyFriendshipQuery = `SELECT profile_id_master,profile_id_slave,relationships_status='accepted'
 FROM profile_relationship WHERE (profile_id_master,profile_id_slave) IN (($1,$2),($2,$1))
 AND deleted_at IS NULL AND relationships_status<>'canceled' FOR UPDATE`
	acceptWeeklyFriendshipQuery = `UPDATE profile_relationship SET relationships_status='accepted',relationships_type='friendship',updated_at=now()
 WHERE profile_id_master=$1 AND profile_id_slave=$2`
	upsertWeeklyFriendshipQuery = `INSERT INTO profile_relationship(profile_id_master,profile_id_slave,relationships_status,relationships_type)
 VALUES($1,$2,'accepted','friendship') ON CONFLICT(profile_id_master,profile_id_slave)
 DO UPDATE SET relationships_status='accepted',relationships_type='friendship',updated_at=now(),deleted_at=NULL`
)

// WeeklyChat reuses the ordinary private room and the same unordered pair lock.
func WeeklyChat(ctx context.Context, tx pgx.Tx, a, b int64) (int64, error) {
	key := fmt.Sprintf("private-chat:%d:%d", min(a, b), max(a, b))
	if _, e := tx.Exec(ctx, acquirePrivateChatLockQuery, key); e != nil {
		return 0, e
	}
	var room int64
	err := tx.QueryRow(ctx, findPrivateChatQuery, a, b).Scan(&room)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, createChatQuery).Scan(&room)
	}
	if err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, upsertParticipantsQuery, []int64{a, b}, room)
	return room, err
}

// WeeklyFriends resolves an outstanding request in either direction, without replacing an accepted edge.
func WeeklyFriends(ctx context.Context, tx pgx.Tx, a, b int64) error {
	if a > b {
		a, b = b, a
	}
	if _, err := tx.Exec(ctx, relationshipPairLockQuery, fmt.Sprintf("profile-relationship:%d:%d", a, b)); err != nil {
		return err
	}
	var from, to int64
	var accepted bool
	err := tx.QueryRow(ctx, findWeeklyFriendshipQuery, a, b).Scan(&from, &to, &accepted)
	if err == nil {
		if accepted {
			return nil
		}
		_, err = tx.Exec(ctx, acceptWeeklyFriendshipQuery, from, to)
		return err
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	_, err = tx.Exec(ctx, upsertWeeklyFriendshipQuery, a, b)
	return err
}
