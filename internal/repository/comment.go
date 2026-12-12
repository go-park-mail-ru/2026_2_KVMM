package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"strconv"

	"kvmm/internal/domain"
)

var ErrInvalidCommentCursor = errors.New("invalid comment cursor")

// CreateComment creates a comment on an existing, published post.
func (r *PostRepository) CreateComment(ctx context.Context, postUID string, authorID int64, text string) error {
	var id int64
	err := r.pool.QueryRow(ctx, `INSERT INTO comment (post_id, author_id, comment_text)
 SELECT id, $2, $3 FROM post WHERE uid = $1::uuid AND deleted_at IS NULL
 AND (suggested_community_id IS NULL OR suggestion_status = 'approved') RETURNING id`, postUID, authorID, text).Scan(&id)
	return normalizePostError(err)
}

// ListComments returns comments in descending order using a keyset cursor.
func (r *PostRepository) ListComments(ctx context.Context, postUID, cursor string, limit int) (domain.CommentsResponse, error) {
	var before int64
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return domain.CommentsResponse{}, ErrInvalidCommentCursor
		}
		before, err = strconv.ParseInt(string(raw), 10, 64)
		if err != nil || before <= 0 {
			return domain.CommentsResponse{}, ErrInvalidCommentCursor
		}
	}
	var postID int64
	if err := r.pool.QueryRow(ctx, `SELECT id FROM post WHERE uid=$1::uuid AND deleted_at IS NULL AND (suggested_community_id IS NULL OR suggestion_status='approved')`, postUID).Scan(&postID); err != nil {
		return domain.CommentsResponse{}, normalizePostError(err)
	}
	rows, err := r.pool.Query(ctx, `SELECT id, author_id, COALESCE(comment_text, ''), created_at FROM comment WHERE post_id=$1 AND deleted_at IS NULL AND ($2::bigint=0 OR id < $2) ORDER BY id DESC LIMIT $3`, postID, before, limit+1)
	if err != nil {
		return domain.CommentsResponse{}, err
	}
	comments := make([]domain.Comment, 0, limit+1)
	for rows.Next() {
		var c domain.Comment
		if err = rows.Scan(&c.ID, &c.AuthorID, &c.Text, &c.CreatedAt); err != nil {
			rows.Close()
			return domain.CommentsResponse{}, err
		}
		comments = append(comments, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return domain.CommentsResponse{}, err
	}
	hasMore := len(comments) > limit
	if hasMore {
		comments = comments[:limit]
	}
	ids := make([]int64, 0, len(comments))
	seen := make(map[int64]bool)
	for _, c := range comments {
		if !seen[c.AuthorID] {
			ids = append(ids, c.AuthorID)
			seen[c.AuthorID] = true
		}
	}
	if len(ids) > 0 {
		if r.profiles == nil {
			return domain.CommentsResponse{}, ErrProfileServiceUnavailable
		}
		profiles, err := r.profiles.GetProfilesByIDs(ctx, ids)
		if err != nil {
			return domain.CommentsResponse{}, err
		}
		byID := make(map[int64]domain.ShortProfile, len(profiles))
		for _, p := range profiles {
			var avatar *string
			if len(p.AvatarURLs) > 0 && p.AvatarURLs[0] != "" {
				avatar = &p.AvatarURLs[0]
			}
			byID[p.ID] = domain.ShortProfile{UID: p.UID, Nickname: p.Nickname, ProfileName: p.ProfileName, Surname: p.Surname, AvatarURL: avatar}
		}
		for i := range comments {
			if p, ok := byID[comments[i].AuthorID]; ok {
				comments[i].Author = p
			} else {
				comments[i].Author.Nickname = "Пользователь недоступен"
			}
		}
	}
	result := domain.CommentsResponse{Comments: comments, HasMore: hasMore}
	if hasMore {
		result.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(comments[len(comments)-1].ID, 10)))
	}
	return result, nil
}

// AttachCommentStats loads comment counts for a page of posts.
func (r *PostRepository) AttachCommentStats(ctx context.Context, posts []domain.Post) error {
	if len(posts) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(posts))
	indexes := make(map[int64][]int, len(posts))
	for i := range posts {
		posts[i].CommentsCount = 0
		ids = append(ids, posts[i].ID)
		indexes[posts[i].ID] = append(indexes[posts[i].ID], i)
	}
	rows, err := r.pool.Query(ctx, `SELECT post_id, count(*) FROM comment WHERE post_id=ANY($1::bigint[]) AND deleted_at IS NULL GROUP BY post_id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, count int64
		if err := rows.Scan(&id, &count); err != nil {
			return err
		}
		for _, i := range indexes[id] {
			posts[i].CommentsCount = count
		}
	}
	return rows.Err()
}
