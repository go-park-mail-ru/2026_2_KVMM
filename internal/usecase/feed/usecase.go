package feed

import (
	"context"

	"kvmm/internal/domain"
	"kvmm/internal/logging"
	sessionusecase "kvmm/internal/usecase/session"
)

type likeStatsReader interface {
	AttachLikeStats(context.Context, []domain.Post, int64) error
}

type repostStatsReader interface {
	AttachRepostStats(context.Context, []domain.Post, int64) error
}

type postParentsReader interface {
	ReadPostParents(context.Context, []domain.Post) ([]domain.Post, error)
}

type postRepository interface {
	ReadFeedPosts(context.Context, int64, int) ([]domain.Post, int64, bool, error)
	ReadFeedPostsByUUID(context.Context, string, int) ([]domain.Post, string, bool, error)
}

// UseCase содержит сценарий получения ленты
type UseCase struct {
	posts    postRepository
	sessions *sessionusecase.UseCase
}

// New создаёт usecase ленты
func New(posts postRepository, sessions ...*sessionusecase.UseCase) *UseCase {
	useCase := &UseCase{posts: posts}
	if len(sessions) > 0 {
		useCase.sessions = sessions[0]
	}
	return useCase
}

// List возвращает страницу ленты публикаций
func (u *UseCase) List(ctx context.Context, cursor int64, limit int) (domain.FeedResponse, error) {
	posts, nextCursor, hasMore, err := u.posts.ReadFeedPosts(ctx, cursor, limit)
	if err != nil {
		logging.LogUseCaseErrorContext(ctx, "feed", "read feed posts", err)
		return domain.FeedResponse{}, err
	}
	if err := u.attachPostStats(ctx, posts, 0); err != nil {
		return domain.FeedResponse{}, err
	}
	parents, err := u.readPostParents(ctx, posts, 0)
	if err != nil {
		return domain.FeedResponse{}, err
	}
	return domain.FeedResponse{
		Posts: posts, Parents: parents,
		Cursor:     cursor,
		Limit:      limit,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

// ListByUID возвращает страницу ленты с UUID-курсором
func (u *UseCase) ListByUID(ctx context.Context, cursorUID string, limit int, sessionToken ...string) (domain.FeedResponse, error) {
	posts, nextUID, hasMore, err := u.posts.ReadFeedPostsByUUID(ctx, cursorUID, limit)
	if err != nil {
		return domain.FeedResponse{}, err
	}
	var viewerID int64
	if u.sessions != nil && len(sessionToken) > 0 && sessionToken[0] != "" {
		if id, _, readErr := u.sessions.Read(sessionToken[0]); readErr == nil {
			viewerID = id
		}
	}
	if err := u.attachPostStats(ctx, posts, viewerID); err != nil {
		return domain.FeedResponse{}, err
	}
	parents, err := u.readPostParents(ctx, posts, viewerID)
	if err != nil {
		return domain.FeedResponse{}, err
	}
	return domain.FeedResponse{Posts: posts, Parents: parents, CursorUID: cursorUID, Limit: limit, HasMore: hasMore, NextCursorUID: nextUID}, nil
}

// readPostParents загружает родительские посты репостов одной пакетной операцией.
func (u *UseCase) readPostParents(ctx context.Context, posts []domain.Post, viewerID int64) ([]domain.Post, error) {
	reader, ok := u.posts.(postParentsReader)
	if !ok {
		return []domain.Post{}, nil
	}
	parents, err := reader.ReadPostParents(ctx, posts)
	if err != nil {
		return nil, err
	}
	if err := u.attachPostStats(ctx, parents, viewerID); err != nil {
		return nil, err
	}
	return parents, nil
}

// attachPostStats добавляет пакетные состояния лайков и репостов для зрителя.
func (u *UseCase) attachPostStats(ctx context.Context, posts []domain.Post, viewerID int64) error {
	if files, ok := u.posts.(interface {
		AttachPostAttachments(context.Context, []domain.Post) error
	}); ok {
		if err := files.AttachPostAttachments(ctx, posts); err != nil {
			return err
		}
	}
	if comments, ok := u.posts.(interface {
		AttachCommentStats(context.Context, []domain.Post) error
	}); ok {
		if err := comments.AttachCommentStats(ctx, posts); err != nil {
			return err
		}
	}
	if likes, ok := u.posts.(likeStatsReader); ok {
		if err := likes.AttachLikeStats(ctx, posts, viewerID); err != nil {
			logging.LogUseCaseErrorContext(ctx, "feed", "attach like stats", err)
			return err
		}
	}
	if reposts, ok := u.posts.(repostStatsReader); ok {
		if err := reposts.AttachRepostStats(ctx, posts, viewerID); err != nil {
			logging.LogUseCaseErrorContext(ctx, "feed", "attach repost stats", err)
			return err
		}
	}
	return nil
}
