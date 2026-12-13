package post

import (
	"context"
	"errors"
	"kvmm/internal/domain"
	"strings"
	"unicode/utf8"
)

var ErrInvalidComment = errors.New("comment text must contain 1 to 256 characters")
var ErrCommentsUnavailable = errors.New("comments repository unavailable")

type commentRepository interface {
	CreateComment(context.Context, string, int64, string) error
	ListComments(context.Context, string, string, int) (domain.CommentsResponse, error)
}
type commentStatsReader interface {
	AttachCommentStats(context.Context, []domain.Post) error
}

func (u *UseCase) CreateComment(ctx context.Context, session, csrf, uid, text string) error {
	if u.sessions == nil {
		return ErrUnauthorized
	}
	id, err := u.authorize(session, csrf)
	if err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if text == "" || utf8.RuneCountInString(text) > 256 {
		return ErrInvalidComment
	}
	r, ok := u.posts.(commentRepository)
	if !ok {
		return ErrCommentsUnavailable
	}
	return r.CreateComment(ctx, uid, id, text)
}
func (u *UseCase) Comments(ctx context.Context, uid, cursor string, limit int) (domain.CommentsResponse, error) {
	r, ok := u.posts.(commentRepository)
	if !ok {
		return domain.CommentsResponse{}, ErrCommentsUnavailable
	}
	if limit < 1 || limit > 50 {
		limit = 20
	}
	return r.ListComments(ctx, uid, cursor, limit)
}

// CreateCommentWithAttachments проверяет и создаёт комментарий с загруженными файлами.
func (u *UseCase) CreateCommentWithAttachments(ctx context.Context, session, csrf, uid, text string, attachments []string) error {
	if len(attachments) == 0 {
		return u.CreateComment(ctx, session, csrf, uid, text)
	}
	if u.sessions == nil {
		return ErrUnauthorized
	}
	id, err := u.authorize(session, csrf)
	if err != nil {
		return err
	}
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > 256 {
		return ErrInvalidComment
	}
	r, ok := u.posts.(interface {
		CreateCommentWithAttachments(context.Context, string, int64, string, []string) error
	})
	if !ok {
		return ErrCommentsUnavailable
	}
	return r.CreateCommentWithAttachments(ctx, uid, id, text, attachments)
}
