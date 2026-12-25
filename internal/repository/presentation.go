package repository

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
)

// A snapshot spans the decision, the full repost chain and its attachments.
func (r *PostRepository) PresentationPage(ctx context.Context, status, cursor string, limit int, viewer int64) (domain.PresentationPage, error) {
	page := domain.PresentationPage{Posts: []domain.Post{}, Versions: map[string]string{}}
	if status == "pending" || status == "approved" {
		if err := r.approveHostPosts(ctx); err != nil {
			return page, err
		}
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SET TRANSACTION ISOLATION LEVEL REPEATABLE READ, READ ONLY"); err != nil {
		return page, err
	}
	err = tx.QueryRow(ctx, "SELECT uid::text FROM presentation").Scan(&page.Session)
	if errors.Is(err, pgx.ErrNoRows) {
		if status == "users" {
			return r.presentationUsers(ctx, tx, page, cursor, limit)
		}
		return page, nil
	}
	if err != nil {
		return page, err
	}
	if status == "users" {
		return r.presentationUsers(ctx, tx, page, cursor, limit)
	}
	if status == "blocked" {
		rows, e := tx.Query(ctx, "SELECT author,label FROM presentation_block")
		if e != nil {
			return page, e
		}
		defer rows.Close()
		page.Blocked = map[int64]string{}
		for rows.Next() {
			var key int64
			var label string
			if e = rows.Scan(&key, &label); e != nil {
				return page, e
			}
			page.Blocked[key] = label
		}
		return page, rows.Err()
	}
	// Approval order is independent of publication time. A hidden ticket remains a valid cursor.
	rows, err := tx.Query(ctx, `SELECT root,uid::text,version,coalesce(ticket,0)
 FROM presentation_queue WHERE status=$1 AND
 (CASE WHEN $1='approved' THEN ticket ELSE root END) < $2
 ORDER BY (CASE WHEN $1='approved' THEN ticket ELSE root END) DESC LIMIT $3`, status, presentationCursor(cursor), limit+1)
	if err != nil {
		return page, err
	}
	var ids []int64
	for rows.Next() {
		if len(ids) == limit {
			page.More = true
			break
		}
		var id, ticket int64
		var uid, version string
		if err = rows.Scan(&id, &uid, &version, &ticket); err != nil {
			rows.Close()
			return page, err
		}
		ids = append(ids, id)
		if status != "approved" {
			ticket = id
		}
		page.Next = strconv.FormatInt(ticket, 10)
		page.Versions[uid] = strconv.FormatInt(ticket, 10) + "." + version
	}
	rows.Close()
	if err = rows.Err(); err != nil || len(ids) == 0 {
		return page, err
	}
	posts := *r
	posts.pool = tx
	rows, err = tx.Query(ctx, `SELECT `+postColumns+` FROM post WHERE id=ANY($1::bigint[]) ORDER BY array_position($1::bigint[],id)`, ids)
	if err != nil {
		return page, err
	}
	for rows.Next() {
		p, e := scanPost(rows)
		if e != nil {
			rows.Close()
			return page, e
		}
		page.Posts = append(page.Posts, p)
	}
	if err = rows.Err(); err != nil {
		return page, err
	}
	ctx = domain.WithPrivacyViewer(ctx, domain.PrivacyViewer{ID: viewer})
	if err = posts.attachPostAuthors(ctx, page.Posts); err != nil {
		return page, err
	}
	page.Parents, err = posts.ReadPostParents(ctx, page.Posts)
	if err != nil {
		return page, err
	}
	for _, group := range [][]domain.Post{page.Posts, page.Parents} {
		for _, p := range group {
			if p.Author.Type == "" || p.RepostFrom != nil && p.RepostFromUID == nil {
				return page, domain.ErrProfileServiceUnavailable
			}
		}
		if err = posts.AttachPostAttachments(ctx, group); err != nil {
			return page, err
		}
		if viewer != 0 {
			if err = posts.AttachLikeStats(ctx, group, viewer); err != nil {
				return page, err
			}
			if err = posts.AttachRepostStats(ctx, group, viewer); err != nil {
				return page, err
			}
		}
	}
	return page, nil
}

func presentationCursor(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return 1<<63 - 1
	}
	return n
}

// Serialize moderators only. Authors never take this lock.
func (r *PostRepository) Moderate(ctx context.Context, a domain.PresentationAction) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockPresentation(ctx, tx); err != nil {
		return err
	}
	var session string
	if err = tx.QueryRow(ctx, "SELECT coalesce((SELECT uid::text FROM presentation),'')").Scan(&session); err != nil {
		return err
	}
	if session != a.Session || (session == "") != (a.Action == "start") {
		return domain.ErrPresentationConflict
	}
	switch a.Action {
	case "start":
		_, err = tx.Exec(ctx, "INSERT INTO presentation(after_id) SELECT coalesce(max(id),0) FROM post")
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO presentation_decision(session_uid, post_id, version, approved)
 SELECT s.uid, q.root, q.version, true FROM presentation_queue q
 JOIN post p ON p.id=q.root CROSS JOIN presentation s
 WHERE p.id <= s.after_id AND p.created_at <= s.started_at ORDER BY q.root`)
	case "end":
		_, err = tx.Exec(ctx, "DELETE FROM presentation")
	case "unblock":
		tag, e := tx.Exec(ctx, "DELETE FROM presentation_block WHERE author=$1", a.Author)
		if e != nil {
			return e
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrPresentationConflict
		}
	case "block", "block_user":
		// Resolve the author on the server, including authors of originals.
		var key int64
		var label string
		if a.Action == "block_user" {
			err = tx.QueryRow(ctx, `SELECT id,nickname FROM profile WHERE uid=$1::uuid AND deleted_at IS NULL`, a.UID).Scan(&key, &label)
		} else {
			err = tx.QueryRow(ctx, `SELECT coalesce(-p.author_community_id,p.author_profile_id),coalesce(c.community_name,u.nickname)
 FROM post p LEFT JOIN profile u ON u.id=p.author_profile_id LEFT JOIN community c ON c.id=p.author_community_id
 WHERE p.uid=$1::uuid`, a.UID).Scan(&key, &label)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPresentationConflict
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "DELETE FROM presentation_decision WHERE post_id IN (SELECT root FROM presentation_queue WHERE $1=ANY(authors) AND root > (SELECT after_id FROM presentation))", key)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO presentation_block VALUES ($1,$2,$3) ON CONFLICT DO NOTHING", session, key, label)
	case "approve", "reject", "hide":
		var id int64
		var version string
		expected := "pending"
		if a.Action == "hide" {
			expected = "approved"
		}
		err = tx.QueryRow(ctx, `SELECT root,version FROM presentation_queue WHERE uid=$1::uuid AND status=$2 AND
 (CASE WHEN status='approved' THEN ticket ELSE root END)::text||'.'||version=$3`, a.UID, expected, a.Version).Scan(&id, &version)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPresentationConflict
		}
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM presentation_decision WHERE post_id=$1", id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "INSERT INTO presentation_decision(session_uid,post_id,version,approved) VALUES ($1,$2,$3,$4)", session, id, version, a.Action == "approve")
	default:
		return domain.ErrPresentationConflict
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostRepository) PresentationUpdate(ctx context.Context) (domain.PresentationUpdate, error) {
	var u domain.PresentationUpdate
	if err := r.approveHostPosts(ctx); err != nil {
		return u, err
	}
	err := r.pool.QueryRow(ctx, `SELECT coalesce((SELECT uid::text FROM presentation),''),
 coalesce(jsonb_object_agg(uid,ticket::text||'.'||version) FILTER(WHERE status='approved'),'{}'),
 md5(coalesce(string_agg(uid::text||version||status,',' ORDER BY root),'')||
 coalesce((SELECT string_agg(author::text,',' ORDER BY author) FROM presentation_block),''))
 FROM presentation_queue`).Scan(&u.Session, &u.Approved, &u.Revision)
	return u, err
}
