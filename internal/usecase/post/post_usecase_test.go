package post

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	postmock "kvmm/internal/mocks/post"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/postsconfig"
	"kvmm/internal/repository"
	sessionusecase "kvmm/internal/usecase/session"
)

type postRepositoryWithRepostsAndParents struct {
	*postmock.MockpostRepository
	*postmock.MockpostRepostRepository
	*postmock.MockpostParentsReader
}

func TestPostUseCaseCRUD(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(posts, sessionusecase.New(session))
	ctx := context.Background()
	authorID := int64(7)
	post := domain.Post{ID: 1, AuthorProfileID: &authorID}

	session.EXPECT().Read("session").Return(authorID, "csrf", nil).Times(3)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	posts.EXPECT().Create(ctx, gomock.Any()).Return(post, nil)
	posts.EXPECT().ReadByID(ctx, int64(1)).Return(post, nil).Times(2)
	posts.EXPECT().Update(ctx, int64(1), gomock.Any()).Return(post, nil)
	posts.EXPECT().Delete(ctx, int64(1)).Return(nil)
	posts.EXPECT().ReadProfilePosts(ctx, int64(7), int64(0), 10).Return([]domain.Post{post}, int64(2), true, nil)

	if _, err := useCase.Create(ctx, "session", "csrf", domain.CreatePostRequest{PostText: "hello"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	text := "updated"
	if _, err := useCase.Update(ctx, "session", "csrf", domain.UpdatePostRequest{PostID: 1, PostText: &text}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if err := useCase.Delete(ctx, "session", "csrf", 1); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if response, err := useCase.UserPosts(ctx, 7, 0, 10); err != nil || len(response.Posts) != 1 {
		t.Fatalf("UserPosts() = %+v, %v", response, err)
	}
}

func TestPostUseCaseErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(posts, sessionusecase.New(session))
	ctx := context.Background()
	authorID := int64(7)
	foreignID := int64(8)
	post := domain.Post{ID: 1, AuthorProfileID: &foreignID}

	longText := make([]rune, 2057)
	for i := range longText {
		longText[i] = 'a'
	}
	session.EXPECT().Read("session").Return(authorID, "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	if _, err := useCase.Create(ctx, "session", "csrf", domain.CreatePostRequest{PostText: string(longText)}); !errors.Is(err, ErrInvalidPost) {
		t.Fatalf("Create(long) error = %v", err)
	}
	session.EXPECT().Read("session").Return(authorID, "csrf", nil)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	posts.EXPECT().ReadByID(ctx, int64(1)).Return(post, nil)
	text := "x"
	if _, err := useCase.Update(ctx, "session", "csrf", domain.UpdatePostRequest{PostID: 1, PostText: &text}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Update(foreign) error = %v", err)
	}
	posts.EXPECT().ReadProfilePosts(ctx, int64(7), int64(0), 10).Return(nil, int64(0), false, repository.ErrProfileNotFound)
	if _, err := useCase.UserPosts(ctx, 7, 0, 10); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("UserPosts() error = %v", err)
	}
}

func TestPostUseCaseLikesRuntimeAndCommunityPosts(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	likes := postmock.NewMockpostLikesRepository(ctrl)
	communityPosts := postmock.NewMockcommunityPostRepository(ctrl)
	communities := postmock.NewMockcommunityPostAuthorizer(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(posts, sessionusecase.New(session), communities)
	useCase.likes = likes
	useCase.communityPosts = communityPosts
	ctx := context.Background()
	communityUID := "550e8400-e29b-41d4-a716-446655440000"
	postUID := "660e8400-e29b-41d4-a716-446655440000"

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(6)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(4)
	likes.EXPECT().LikeByUUID(ctx, int64(7), postUID).Return(nil)
	likes.EXPECT().UnlikeByUUID(ctx, int64(7), postUID).Return(nil)
	likes.EXPECT().ListPostFriendLikers(ctx, int64(7), postUID, "", 10).Return(domain.PostLikersResponse{}, nil)
	if err := useCase.Like(ctx, "session", "csrf", postUID); err != nil {
		t.Fatalf("Like() error = %v", err)
	}
	if err := useCase.Unlike(ctx, "session", "csrf", postUID); err != nil {
		t.Fatalf("Unlike() error = %v", err)
	}
	if _, err := useCase.PostLikers(ctx, "session", postUID, "", 10); err != nil {
		t.Fatalf("PostLikers() error = %v", err)
	}
	if values, err := useCase.Runtime("session"); err != nil || values["likes_enabled"] != true {
		t.Fatalf("Runtime() = %v, %v", values, err)
	}

	text := "Go"
	communities.EXPECT().AuthorizePostWrite(ctx, int64(7), communityUID).Return(int64(3), "Go community", nil).Times(2)
	communityPosts.EXPECT().Create(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, params repository.CreatePostParams) (domain.Post, error) {
		if params.AuthorCommunityID == nil || *params.AuthorCommunityID != 3 || params.PostText == nil || *params.PostText != "Go" {
			t.Fatalf("unexpected create params: %+v", params)
		}
		return domain.Post{}, nil
	})
	communityPosts.EXPECT().DeleteCommunityPostByUUID(ctx, postUID, int64(3)).Return(nil)
	post, err := useCase.CreateCommunityPost(ctx, "session", "csrf", domain.CommunityPostRequest{CommunityUID: communityUID, PostText: &text})
	if err != nil || post.Author.Type != domain.AuthorCommunity || post.Author.Name != "Go community" {
		t.Fatalf("CreateCommunityPost() = %+v, %v", post, err)
	}
	if err := useCase.DeleteCommunityPost(ctx, "session", "csrf", communityUID, postUID); err != nil {
		t.Fatalf("DeleteCommunityPost() error = %v", err)
	}
}

func TestPostUseCaseSuggestedPostsAndErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	communityPosts := postmock.NewMockcommunityPostRepository(ctrl)
	communities := postmock.NewMockcommunityPostAuthorizer(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(posts, sessionusecase.New(session), communities)
	useCase.communityPosts = communityPosts
	ctx := context.Background()
	communityUID := "550e8400-e29b-41d4-a716-446655440000"
	postUID := "660e8400-e29b-41d4-a716-446655440000"
	text := "Suggested"

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(3)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	communities.EXPECT().CommunityIDByUID(ctx, communityUID).Return(int64(3), nil)
	communityPosts.EXPECT().CreateSuggestedCommunityPost(ctx, gomock.Any()).Return(domain.Post{ID: 1}, nil)
	if _, err := useCase.SuggestCommunityPost(ctx, "session", "csrf", domain.SuggestCommunityPostRequest{CommunityUID: communityUID, PostText: &text}); err != nil {
		t.Fatalf("SuggestCommunityPost() error = %v", err)
	}
	communities.EXPECT().AuthorizePostWrite(ctx, int64(7), communityUID).Return(int64(3), "Go", nil).Times(2)
	communityPosts.EXPECT().ApproveSuggestedCommunityPost(ctx, postUID, int64(3)).Return(domain.Post{ID: 1}, nil)
	communityPosts.EXPECT().RejectSuggestedCommunityPost(ctx, postUID, int64(3)).Return(nil)
	if _, err := useCase.ApproveSuggestedCommunityPost(ctx, "session", "csrf", communityUID, postUID); err != nil {
		t.Fatalf("ApproveSuggestedCommunityPost() error = %v", err)
	}
	if err := useCase.RejectSuggestedCommunityPost(ctx, "session", "csrf", communityUID, postUID); err != nil {
		t.Fatalf("RejectSuggestedCommunityPost() error = %v", err)
	}
	if _, err := New(posts, sessionusecase.New(session)).CommunityPosts(ctx, communityUID, "", 10); !errors.Is(err, ErrCommunityServiceUnavailable) {
		t.Fatalf("CommunityPosts(unavailable) error = %v", err)
	}
}

func TestPostUseCaseRepostsAndProfileFeed(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	reposts := postmock.NewMockpostRepostRepository(ctrl)
	parents := postmock.NewMockpostParentsReader(ctrl)
	likes := postmock.NewMockpostLikesRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(postRepositoryWithRepostsAndParents{posts, reposts, parents}, sessionusecase.New(session))
	useCase.likes = likes
	ctx := context.Background()
	postUID := "550e8400-e29b-41d4-a716-446655440000"
	profileUID := "660e8400-e29b-41d4-a716-446655440000"
	repost := domain.Post{ID: 2, UID: postUID}
	parent := domain.Post{ID: 1, UID: profileUID}

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(3)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(2)
	reposts.EXPECT().CreateRepostByUUID(ctx, int64(7), postUID).Return(repost, nil)
	parents.EXPECT().ReadPostParents(ctx, []domain.Post{repost}).Return([]domain.Post{parent}, nil).Times(2)
	likes.EXPECT().AttachLikeStats(ctx, []domain.Post{parent}, int64(7)).Return(nil).Times(2)
	likes.EXPECT().AttachLikeStats(ctx, []domain.Post{repost}, int64(7)).Return(nil)
	if response, err := useCase.Repost(ctx, "session", "csrf", domain.RepostPostRequest{RepostFromUID: postUID}); err != nil || len(response.Parents) != 1 {
		t.Fatalf("Repost() = %+v, %v", response, err)
	}
	reposts.EXPECT().RemoveRepostByUUID(ctx, int64(7), postUID).Return("repost-uid", nil)
	if response, err := useCase.RemoveRepost(ctx, "session", "csrf", postUID); err != nil || response.RepostUID != "repost-uid" {
		t.Fatalf("RemoveRepost() = %+v, %v", response, err)
	}

	posts.EXPECT().ReadProfilePostsByUUID(ctx, profileUID, "", 10).Return([]domain.Post{repost}, "next", true, nil)
	likes.EXPECT().AttachLikeStats(ctx, []domain.Post{repost}, int64(7)).Return(nil)
	if response, err := useCase.UserPostsByUID(ctx, profileUID, "", 10, "session"); err != nil || len(response.Parents) != 1 || response.NextCursorUID != "next" {
		t.Fatalf("UserPostsByUID() = %+v, %v", response, err)
	}
}

func TestPostUseCaseCommunityLists(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	communityPosts := postmock.NewMockcommunityPostRepository(ctrl)
	communities := postmock.NewMockcommunityPostAuthorizer(ctrl)
	likes := postmock.NewMockpostLikesRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	useCase := New(posts, sessionusecase.New(session), communities)
	useCase.communityPosts = communityPosts
	useCase.likes = likes
	ctx := context.Background()
	communityUID := "550e8400-e29b-41d4-a716-446655440000"
	post := domain.Post{ID: 1}

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(3)
	communityPosts.EXPECT().ReadCommunityPostsByUID(ctx, communityUID, "", 10).Return([]domain.Post{post}, "next", true, nil)
	likes.EXPECT().AttachLikeStats(ctx, []domain.Post{post}, int64(7)).Return(nil)
	if response, err := useCase.CommunityPosts(ctx, communityUID, "", 10, "session"); err != nil || len(response.Posts) != 1 || response.NextCursor != "next" {
		t.Fatalf("CommunityPosts() = %+v, %v", response, err)
	}
	communities.EXPECT().AuthorizePostWrite(ctx, int64(7), communityUID).Return(int64(3), "Go", nil)
	communityPosts.EXPECT().ReadSuggestedCommunityPosts(ctx, int64(3), "", 10).Return([]domain.Post{post}, "next", true, nil)
	likes.EXPECT().AttachLikeStats(ctx, []domain.Post{post}, int64(7)).Return(nil)
	if response, err := useCase.SuggestedCommunityPosts(ctx, "session", communityUID, "", 10); err != nil || len(response.Posts) != 1 || response.NextCursor != "next" {
		t.Fatalf("SuggestedCommunityPosts() = %+v, %v", response, err)
	}
}

func TestPostUseCaseUpdateByUIDDeleteAndRuntimeCache(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	communityPosts := postmock.NewMockcommunityPostRepository(ctrl)
	communities := postmock.NewMockcommunityPostAuthorizer(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	cache := postsconfig.New(func(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
		return domain.OnlineConfSnapshot{Scope: scope}, nil
	})
	useCase := NewWithRuntime(posts, sessionusecase.New(session), cache, communities)
	useCase.communityPosts = communityPosts
	ctx := context.Background()
	const communityUID = "550e8400-e29b-41d4-a716-446655440000"
	const postUID = "660e8400-e29b-41d4-a716-446655440000"
	text := "updated"

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(4)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	posts.EXPECT().UpdateByUUID(ctx, postUID, int64(7), gomock.Any()).DoAndReturn(func(_ context.Context, uid string, profileID int64, params repository.UpdatePostParams) (domain.Post, error) {
		if uid != postUID || profileID != 7 || params.PostText == nil || *params.PostText != text {
			t.Fatalf("unexpected update params: %+v", params)
		}
		return domain.Post{UID: uid}, nil
	})
	if post, err := useCase.UpdateByUID(ctx, "session", "csrf", domain.UpdatePostRequest{PostUID: postUID, PostText: &text}); err != nil || post.UID != postUID {
		t.Fatalf("UpdateByUID() = %+v, %v", post, err)
	}
	posts.EXPECT().DeleteByUUID(ctx, postUID, int64(7)).Return(nil)
	if err := useCase.DeleteByUID(ctx, "session", "csrf", postUID); err != nil {
		t.Fatalf("DeleteByUID() = %v", err)
	}
	communities.EXPECT().AuthorizePostWrite(ctx, int64(7), communityUID).Return(int64(3), "Go", nil)
	communityPosts.EXPECT().UpdateCommunityPostByUUID(ctx, postUID, int64(3), gomock.Any()).Return(domain.Post{UID: postUID}, nil)
	if post, err := useCase.UpdateCommunityPost(ctx, "session", "csrf", domain.UpdateCommunityPostRequest{CommunityUID: communityUID, PostUID: postUID, PostText: &text}); err != nil || post.Author.Type != domain.AuthorCommunity {
		t.Fatalf("UpdateCommunityPost() = %+v, %v", post, err)
	}
	if values, err := useCase.Runtime("session"); err != nil || values["max_text_length"] != postsconfig.DefaultMaxTextLength {
		t.Fatalf("Runtime() = %v, %v", values, err)
	}
}
