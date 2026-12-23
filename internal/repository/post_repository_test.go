package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func postRows(ids ...int64) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{
		"id", "uid", "post_text", "author_profile_id", "author_community_id", "repost_from",
		"created_at", "updated_at", "deleted_at", "likes_count", "comments_count", "reposts_count",
	})
	for _, id := range ids {
		rows.AddRow(
			id,
			pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
			"post text",
			id,
			nil,
			nil,
			time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
			nil,
			nil,
			int64(3), int64(4), int64(2),
		)
	}
	return rows
}

type postTestProfileService struct{}

func (postTestProfileService) GetProfileIDByUID(context.Context, string) (int64, error) {
	return 1, nil
}

func (postTestProfileService) GetProfilesByIDs(_ context.Context, ids []int64) ([]domain.Profile, error) {
	profiles := make([]domain.Profile, 0, len(ids))
	for _, id := range ids {
		name := "Alice"
		profiles = append(profiles, domain.Profile{ID: id, UID: "550e8400-e29b-41d4-a716-446655440000", Nickname: name, AvatarURLs: []string{"/api/media/avatar.png"}})
	}
	return profiles, nil
}

func (s postTestProfileService) GetVisibleProfilesByIDs(ctx context.Context, ids []int64, _ int64, _ string) ([]domain.VisibleProfile, error) {
	profiles, err := s.GetProfilesByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]domain.VisibleProfile, 0, len(profiles))
	for _, p := range profiles {
		out = append(out, domain.VisibleProfile{Profile: p})
	}
	return out, nil
}

type unavailablePostTestProfileService struct{}

func (unavailablePostTestProfileService) GetProfileIDByUID(context.Context, string) (int64, error) {
	return 0, ErrProfileServiceUnavailable
}

func (unavailablePostTestProfileService) GetProfilesByIDs(context.Context, []int64) ([]domain.Profile, error) {
	return nil, ErrProfileServiceUnavailable
}

func (unavailablePostTestProfileService) GetVisibleProfilesByIDs(context.Context, []int64, int64, string) ([]domain.VisibleProfile, error) {
	return nil, ErrProfileServiceUnavailable
}

type postTestCommunityService struct{}

func (postTestCommunityService) CommunityIDByUID(context.Context, string) (int64, error) {
	return 2, nil
}

func (postTestCommunityService) GetCommunitiesByIDs(_ context.Context, ids []int64) ([]domain.Community, error) {
	communities := make([]domain.Community, 0, len(ids))
	for _, id := range ids {
		communities = append(communities, domain.Community{ID: id, UID: "550e8400-e29b-41d4-a716-446655440000", Name: "Nexly"})
	}
	return communities, nil
}

func TestPostRepositoryKeepsPostsWithAvailableAuthors(t *testing.T) {
	profileID, communityID := int64(1), int64(2)
	repository := NewPostRepository(nil, unavailablePostTestProfileService{}, postTestCommunityService{})

	posts := repository.attachAvailablePostAuthors(context.Background(), []domain.Post{
		{ID: 1, AuthorProfileID: &profileID},
		{ID: 2, AuthorCommunityID: &communityID},
	})

	if len(posts) != 1 || posts[0].ID != 2 || posts[0].Author.Type != domain.AuthorCommunity {
		t.Fatalf("attachAvailablePostAuthors() = %+v, want only available community post", posts)
	}
}

func TestPostRepositoryCRUD(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewPostRepository(mock, postTestProfileService{})
	text := "hello"
	authorID := int64(1)

	if _, err := repository.Create(ctx, CreatePostParams{}); !errors.Is(err, ErrInvalidPostAuthor) {
		t.Fatalf("Create(without author) error = %v", err)
	}
	communityID := int64(2)
	if _, err := repository.Create(ctx, CreatePostParams{AuthorProfileID: &authorID, AuthorCommunityID: &communityID}); !errors.Is(err, ErrInvalidPostAuthor) {
		t.Fatalf("Create(with two authors) error = %v", err)
	}

	mock.ExpectQuery("(?s)INSERT INTO post .*RETURNING .*uid,").
		WithArgs(text, authorID, nil).
		WillReturnRows(postRows(1))
	created, err := repository.Create(ctx, CreatePostParams{PostText: &text, AuthorProfileID: &authorID})
	if err != nil || created.ID != 1 || created.Author.AvatarURL == "" {
		t.Fatalf("Create() = %+v, %v", created, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("WHERE post.id = $1")).
		WithArgs(int64(1)).
		WillReturnRows(postRows(1))
	if post, err := repository.ReadByID(ctx, 1); err != nil || post.ID != 1 {
		t.Fatalf("ReadByID() = %+v, %v", post, err)
	}

	newText := "updated"
	updateQuery := regexp.QuoteMeta("UPDATE post SET")
	mock.ExpectQuery(updateQuery).
		WithArgs(newText, int64(1)).
		WillReturnRows(postRows(1))
	if post, err := repository.Update(ctx, 1, UpdatePostParams{PostText: &newText}); err != nil || post.ID != 1 {
		t.Fatalf("Update() = %+v, %v", post, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("WHERE post.id = $1")).
		WithArgs(int64(1)).
		WillReturnRows(postRows(1))
	if _, err := repository.Update(ctx, 1, UpdatePostParams{}); err != nil {
		t.Fatalf("Update(empty) error = %v", err)
	}

	mock.ExpectExec(regexp.QuoteMeta("UPDATE post")).
		WithArgs(int64(1)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.Delete(ctx, 1); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	mock.ExpectExec(regexp.QuoteMeta("UPDATE post")).
		WithArgs(int64(2)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.Delete(ctx, 2); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("Delete(missing) error = %v", err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("WHERE post.id = $1")).
		WithArgs(int64(3)).
		WillReturnError(pgx.ErrNoRows)
	if _, err := repository.ReadByID(ctx, 3); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("ReadByID(missing) error = %v", err)
	}
}

func TestPostRepositoryLists(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewPostRepository(mock, postTestProfileService{})

	if _, _, _, err := repository.ReadProfilePosts(ctx, 0, 0, 10); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("ReadProfilePosts(invalid) error = %v", err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("WHERE post.author_profile_id = $1")).
		WithArgs(int64(1), int64(0), 3).
		WillReturnRows(postRows(3, 2, 1))
	posts, next, more, err := repository.ReadProfilePosts(ctx, 1, -1, 2)
	if err != nil || len(posts) != 2 || next != 2 || !more {
		t.Fatalf("ReadProfilePosts() = %d, %d, %v, %v", len(posts), next, more, err)
	}

	if _, _, _, err := repository.ReadRelationshipPosts(ctx, 0, 0, 10, nil); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("ReadRelationshipPosts(invalid) error = %v", err)
	}
	mock.ExpectQuery(regexp.QuoteMeta("FROM profile_relationship pr")).
		WithArgs(int64(1), int64(0), 3, []string{"family"}).
		WillReturnRows(postRows(4))
	posts, next, more, err = repository.ReadRelationshipPosts(ctx, 1, 0, 2, []string{"family"})
	if err != nil || len(posts) != 1 || next != 4 || more {
		t.Fatalf("ReadRelationshipPosts() = %d, %d, %v, %v", len(posts), next, more, err)
	}

	mock.ExpectQuery(regexp.QuoteMeta("ORDER BY post.id DESC")).
		WithArgs(int64(0), 2).
		WillReturnRows(postRows(6, 5))
	posts, next, more, err = repository.ReadFeedPosts(ctx, -1, 1)
	if err != nil || len(posts) != 1 || next != 6 || !more {
		t.Fatalf("ReadFeedPosts() = %d, %d, %v, %v", len(posts), next, more, err)
	}
}

func TestPostPagination(t *testing.T) {
	posts, next, more := paginatePosts(nil, 2)
	if len(posts) != 0 || next != 0 || more {
		t.Fatal("empty post pagination is incorrect")
	}
	posts, next, more = paginatePosts([]domain.Post{{ID: 1}, {ID: 2}, {ID: 3}}, 2)
	if len(posts) != 2 || next != 2 || !more {
		t.Fatal("post pagination is incorrect")
	}
}

func TestPostRepositoryRepostAndParents(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewPostRepository(mock, postTestProfileService{})
	sourceUID := "550e8400-e29b-41d4-a716-446655440000"

	repostRows := pgxmock.NewRows([]string{
		"id", "uid", "post_text", "author_profile_id", "author_community_id", "repost_from",
		"created_at", "updated_at", "deleted_at", "likes_count", "comments_count", "reposts_count",
	}).AddRow(
		int64(10), pgtype.UUID{Bytes: [16]byte{2}, Valid: true}, nil, int64(1), nil, int64(5),
		time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC), nil, nil, int64(0), int64(0), int64(0),
	)
	mock.ExpectQuery(queryPattern(createRepostByUUIDQuery)).
		WithArgs(int64(1), sourceUID).
		WillReturnRows(repostRows)
	repost, err := repository.CreateRepostByUUID(ctx, 1, sourceUID)
	if err != nil || repost.PostText != nil || repost.RepostFrom == nil || *repost.RepostFrom != 5 {
		t.Fatalf("CreateRepostByUUID() = %+v, %v", repost, err)
	}

	posts := []domain.Post{repost}
	mock.ExpectQuery(queryPattern(readPostParentsQuery)).
		WithArgs([]int64{5}).
		WillReturnRows(postRows(5))
	parents, err := repository.ReadPostParents(ctx, posts)
	if err != nil || len(parents) != 1 || posts[0].RepostFromUID == nil {
		t.Fatalf("ReadPostParents() = %+v, %+v, %v", posts, parents, err)
	}
}

func TestPostRepositoryUUIDCommunityAndLikeOperations(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewPostRepository(mock, postTestProfileService{})
	const postUID = "550e8400-e29b-41d4-a716-446655440000"
	text := "updated"

	mock.ExpectQuery(queryPattern(removeRepostByUUIDQuery)).WithArgs(int64(1), postUID).WillReturnRows(
		pgxmock.NewRows([]string{"uid"}).AddRow(pgtype.UUID{Bytes: [16]byte{9}, Valid: true}),
	)
	if uid, err := repository.RemoveRepostByUUID(ctx, 1, postUID); err != nil || uid == "" {
		t.Fatalf("RemoveRepostByUUID() = %q, %v", uid, err)
	}
	mock.ExpectQuery(queryPattern(removeRepostByUUIDQuery)).WithArgs(int64(1), "missing").WillReturnError(pgx.ErrNoRows)
	if _, err := repository.RemoveRepostByUUID(ctx, 1, "missing"); !errors.Is(err, ErrRepostNotFound) {
		t.Fatalf("RemoveRepostByUUID(missing) = %v", err)
	}

	mock.ExpectQuery(queryPattern(createSuggestedCommunityPostQuery)).WithArgs("suggested", int64(1), int64(2)).WillReturnRows(postRows(10))
	post, err := repository.CreateSuggestedCommunityPost(ctx, CreateSuggestedCommunityPostParams{PostText: stringPointer("suggested"), AuthorProfileID: 1, SuggestedCommunityID: 2})
	if err != nil || post.ID != 10 {
		t.Fatalf("CreateSuggestedCommunityPost() = %+v, %v", post, err)
	}

	mock.ExpectQuery(queryPattern(updatePostByUUIDQuery)).WithArgs(text, postUID, int64(1)).WillReturnRows(postRows(11))
	post, err = repository.UpdateByUUID(ctx, postUID, 1, UpdatePostParams{PostText: &text})
	if err != nil || post.ID != 11 {
		t.Fatalf("UpdateByUUID() = %+v, %v", post, err)
	}
	mock.ExpectExec(queryPattern(deletePostByUUIDQuery)).WithArgs(postUID, int64(1)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.DeleteByUUID(ctx, postUID, 1); err != nil {
		t.Fatalf("DeleteByUUID() = %v", err)
	}
	mock.ExpectExec(queryPattern(deletePostByUUIDQuery)).WithArgs("missing", int64(1)).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.DeleteByUUID(ctx, "missing", 1); !errors.Is(err, ErrPostNotFound) {
		t.Fatalf("DeleteByUUID(missing) = %v", err)
	}

	mock.ExpectQuery(queryPattern(updateCommunityPostByUUIDQuery)).WithArgs(text, postUID, int64(2)).WillReturnRows(postRows(12))
	if post, err = repository.UpdateCommunityPostByUUID(ctx, postUID, 2, UpdatePostParams{PostText: &text}); err != nil || post.ID != 12 {
		t.Fatalf("UpdateCommunityPostByUUID() = %+v, %v", post, err)
	}
	mock.ExpectExec(queryPattern(deleteCommunityPostByUUIDQuery)).WithArgs(postUID, int64(2)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.DeleteCommunityPostByUUID(ctx, postUID, 2); err != nil {
		t.Fatalf("DeleteCommunityPostByUUID() = %v", err)
	}

	mock.ExpectQuery(queryPattern(likePostByUUIDQuery)).WithArgs(int64(1), postUID).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(1)))
	if err := repository.LikeByUUID(ctx, 1, postUID); err != nil {
		t.Fatalf("LikeByUUID() = %v", err)
	}
	mock.ExpectExec(queryPattern(removePostLikeByUUIDQuery)).WithArgs(int64(1), postUID).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	mock.ExpectQuery(queryPattern(readPostIDByUUIDQuery)).WithArgs(postUID).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(11)))
	if err := repository.UnlikeByUUID(ctx, 1, postUID); err != nil {
		t.Fatalf("UnlikeByUUID() = %v", err)
	}

	stats := []domain.Post{{ID: 11, LikesCount: 3, RepostsCount: 2}}
	mock.ExpectQuery(queryPattern(postLikeSummaryQuery)).WithArgs([]int64{11}, int64(1)).WillReturnRows(pgxmock.NewRows([]string{"post_id"}).AddRow(int64(11)))
	if err := repository.AttachLikeStats(ctx, stats, 1); err != nil || stats[0].LikesCount != 3 || !stats[0].IsLikedByMe {
		t.Fatalf("AttachLikeStats() = %+v, %v", stats, err)
	}
	mock.ExpectQuery(queryPattern(postRepostSummaryQuery)).WithArgs([]int64{11}, int64(1)).WillReturnRows(pgxmock.NewRows([]string{"post_id"}).AddRow(int64(11)))
	if err := repository.AttachRepostStats(ctx, stats, 1); err != nil || stats[0].RepostsCount != 2 || !stats[0].IsRepostedByMe {
		t.Fatalf("AttachRepostStats() = %+v, %v", stats, err)
	}
}
