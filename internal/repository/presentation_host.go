package repository

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Only the explicitly selected host can publish directly. A changed foreign
// source still requires review, even when the host made the original repost.
const hostPosts = `
 SELECT s.uid AS session_uid, q.root, q.version
 FROM presentation s
 JOIN onlineconf_entry e ON e.scope='frontend' AND e.name='demo_feed' AND e.kind='flag' AND e.rollout=0
 JOIN onlineconf_flag_target t ON t.entry_id=e.id AND t.mode='include'
 JOIN presentation_queue q ON q.authors[1]=t.profile_id AND q.status='pending'
 WHERE NOT EXISTS (SELECT FROM onlineconf_flag_target other
                   WHERE other.entry_id=e.id AND other.profile_id<>t.profile_id)
 AND (q.ticket IS NULL OR t.profile_id=ALL(q.authors))`

// Decisions are recorded only by presentation readers, never by ordinary writers.
func (r *PostRepository) approveHostPosts(ctx context.Context) error {
	var pending bool
	if err := r.pool.QueryRow(ctx, "SELECT EXISTS ("+hostPosts+")").Scan(&pending); err != nil || !pending {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockPresentation(ctx, tx); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, hostPosts+" ORDER BY q.root")
	if err != nil {
		return err
	}
	type candidate struct {
		session, version string
		id               int64
	}
	var posts []candidate
	for rows.Next() {
		var post candidate
		if err = rows.Scan(&post.session, &post.id, &post.version); err != nil {
			rows.Close()
			return err
		}
		posts = append(posts, post)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, post := range posts {
		if _, err = tx.Exec(ctx, "DELETE FROM presentation_decision WHERE post_id=$1", post.id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "INSERT INTO presentation_decision(session_uid,post_id,version,approved) VALUES ($1,$2,$3,true)", post.session, post.id, post.version); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func lockPresentation(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(79421017)")
	return err
}
