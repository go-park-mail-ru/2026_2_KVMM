package posts

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	postmock "kvmm/internal/mocks/post"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/repository"
	postusecase "kvmm/internal/usecase/post"
	sessionusecase "kvmm/internal/usecase/session"

	"github.com/gorilla/mux"
)

type handlerPostRepository struct{}

func (handlerPostRepository) Create(_ context.Context, params repository.CreatePostParams) (domain.Post, error) {
	return domain.Post{ID: 1, PostText: copyPostText(params.PostText)}, nil
}
func (handlerPostRepository) ReadByID(context.Context, int64) (domain.Post, error) {
	return domain.Post{}, nil
}
func (handlerPostRepository) UpdateByUUID(_ context.Context, uid string, _ int64, params repository.UpdatePostParams) (domain.Post, error) {
	return domain.Post{UID: uid, PostText: copyPostText(params.PostText)}, nil
}
func (handlerPostRepository) DeleteByUUID(context.Context, string, int64) error { return nil }
func (handlerPostRepository) ReadProfilePostsByUUID(context.Context, string, string, int) ([]domain.Post, string, bool, error) {
	return []domain.Post{{ID: 1}}, "", false, nil
}
func (handlerPostRepository) ReadProfilePosts(context.Context, int64, int64, int) ([]domain.Post, int64, bool, error) {
	return nil, 0, false, nil
}
func (handlerPostRepository) Update(context.Context, int64, repository.UpdatePostParams) (domain.Post, error) {
	return domain.Post{}, nil
}
func (handlerPostRepository) Delete(context.Context, int64) error { return nil }
func (handlerPostRepository) UpdateCommunityPostByUUID(_ context.Context, uid string, _ int64, params repository.UpdatePostParams) (domain.Post, error) {
	return domain.Post{UID: uid, PostText: copyPostText(params.PostText)}, nil
}
func (handlerPostRepository) DeleteCommunityPostByUUID(context.Context, string, int64) error {
	return nil
}
func (handlerPostRepository) ReadCommunityPostsByUID(context.Context, string, string, int) ([]domain.Post, string, bool, error) {
	return []domain.Post{{ID: 1}}, "", false, nil
}
func (handlerPostRepository) CreateSuggestedCommunityPost(_ context.Context, params repository.CreateSuggestedCommunityPostParams) (domain.Post, error) {
	return domain.Post{ID: 2, PostText: copyPostText(params.PostText)}, nil
}
func (handlerPostRepository) ReadSuggestedCommunityPosts(context.Context, int64, string, int) ([]domain.Post, string, bool, error) {
	return []domain.Post{{ID: 2}}, "", false, nil
}
func (handlerPostRepository) ApproveSuggestedCommunityPost(_ context.Context, uid string, _ int64) (domain.Post, error) {
	return domain.Post{UID: uid}, nil
}
func (handlerPostRepository) RejectSuggestedCommunityPost(context.Context, string, int64) error {
	return nil
}
func (handlerPostRepository) LikeByUUID(context.Context, int64, string) error   { return nil }
func (handlerPostRepository) UnlikeByUUID(context.Context, int64, string) error { return nil }
func (handlerPostRepository) ListPostFriendLikers(context.Context, int64, string, string, int) (domain.PostLikersResponse, error) {
	return domain.PostLikersResponse{}, nil
}
func (handlerPostRepository) AttachLikeStats(context.Context, []domain.Post, int64) error { return nil }
func (handlerPostRepository) CreateRepostByUUID(_ context.Context, _ int64, uid string) (domain.Post, error) {
	return domain.Post{UID: "660e8400-e29b-41d4-a716-446655440000", RepostFromUID: &uid}, nil
}
func (handlerPostRepository) RemoveRepostByUUID(_ context.Context, _ int64, uid string) (string, error) {
	return uid, nil
}
func (handlerPostRepository) ReadPostParents(context.Context, []domain.Post) ([]domain.Post, error) {
	return []domain.Post{{UID: "770e8400-e29b-41d4-a716-446655440000"}}, nil
}

func copyPostText(value *string) *string {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func stringPtr(value string) *string { return &value }

type handlerCommunityAuthorizer struct{}

func (handlerCommunityAuthorizer) CommunityIDByUID(context.Context, string) (int64, error) {
	return 11, nil
}
func (handlerCommunityAuthorizer) AuthorizePostWrite(context.Context, int64, string) (int64, string, error) {
	return 11, "Go", nil
}

func postRequest(method, path string, value any) *http.Request {
	body, _ := json.Marshal(value)
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
	request.Header.Set("X-CSRF-Token", "csrf")
	return request
}
func TestPostHandlers(t *testing.T) {
	ctrl := gomock.NewController(t)
	posts := postmock.NewMockpostRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	h := NewPostHandler(postusecase.New(posts, sessionusecase.New(session)))
	ctx := gomock.Any()
	authorID := int64(7)
	post := domain.Post{ID: 1, AuthorProfileID: &authorID}
	postUID := "550e8400-e29b-41d4-a716-446655440000"
	posts.EXPECT().UpdateByUUID(ctx, postUID, int64(7), gomock.Any()).Return(post, nil)
	posts.EXPECT().DeleteByUUID(ctx, postUID, int64(7)).Return(nil)
	posts.EXPECT().ReadProfilePostsByUUID(ctx, "660e8400-e29b-41d4-a716-446655440000", "", 10).Return([]domain.Post{post}, "", true, nil)

	session.EXPECT().Read("session").Return(authorID, "csrf", nil).Times(3)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	posts.EXPECT().Create(ctx, gomock.Any()).Return(post, nil)

	w := httptest.NewRecorder()
	h.Create(w, postRequest(http.MethodPost, "/api/posts/create", domain.CreatePostRequest{PostText: "hello"}))
	if w.Code != http.StatusCreated {
		t.Fatalf("Create() status = %d", w.Code)
	}
	text := "updated"
	w = httptest.NewRecorder()
	h.Update(w, postRequest(http.MethodPatch, "/api/posts/update", domain.UpdatePostRequest{PostUID: postUID, PostText: &text}))
	if w.Code != http.StatusOK {
		t.Fatalf("Update() status = %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.Delete(w, postRequest(http.MethodDelete, "/api/posts/delete?post_uid="+postUID, nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("Delete() status = %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.UserPosts(w, httptest.NewRequest(http.MethodGet, "/api/posts/user?profile_uid=660e8400-e29b-41d4-a716-446655440000", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("UserPosts() status = %d", w.Code)
	}
}

func TestPostHandlerValidationAndErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	h := NewPostHandler(postusecase.New(postmock.NewMockpostRepository(ctrl), sessionusecase.New(sessionmock.NewMockSessionReader(ctrl))))
	w := httptest.NewRecorder()
	h.Delete(w, httptest.NewRequest(http.MethodDelete, "/api/posts/delete?post_id=1", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status = %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.UserPosts(w, httptest.NewRequest(http.MethodGet, "/api/posts/user?profile_id=7", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid profile id status = %d", w.Code)
	}

	for _, test := range []struct {
		err    error
		status int
	}{
		{postusecase.ErrUnauthorized, http.StatusUnauthorized},
		{postusecase.ErrInvalidCSRF, http.StatusForbidden},
		{postusecase.ErrForbidden, http.StatusForbidden},
		{postusecase.ErrInvalidPost, http.StatusBadRequest},
		{postusecase.ErrPostNotFound, http.StatusNotFound},
		{errors.New("internal"), http.StatusInternalServerError},
	} {
		w = httptest.NewRecorder()
		h.writeError(w, test.err)
		if w.Code != test.status {
			t.Errorf("writeError(%v) status = %d", test.err, w.Code)
		}
	}
}

func TestPostHandlersAdditionalValidation(t *testing.T) {
	ctrl := gomock.NewController(t)
	h := NewPostHandler(postusecase.New(postmock.NewMockpostRepository(ctrl), sessionusecase.New(sessionmock.NewMockSessionReader(ctrl))))
	validUID := "550e8400-e29b-41d4-a716-446655440000"
	tests := []struct {
		name string
		hit  func(http.ResponseWriter, *http.Request)
		req  *http.Request
	}{
		{"like", h.Like, httptest.NewRequest(http.MethodPut, "/posts/x/like", nil)},
		{"unlike", h.Unlike, httptest.NewRequest(http.MethodDelete, "/posts/x/like", nil)},
		{"likers pagination", h.Likers, httptest.NewRequest(http.MethodGet, "/posts/"+validUID+"/likes?limit=51", nil)},
		{"repost", h.Repost, postRequest(http.MethodPost, "/posts/repost", domain.RepostPostRequest{RepostFromUID: "x"})},
		{"remove repost", h.RemoveRepost, httptest.NewRequest(http.MethodDelete, "/posts/repost?repost_from=x", nil)},
		{"create community", h.CreateCommunity, postRequest(http.MethodPost, "/community-posts/create", domain.CommunityPostRequest{CommunityUID: "x"})},
		{"update community", h.UpdateCommunity, postRequest(http.MethodPatch, "/community-posts/update", domain.UpdateCommunityPostRequest{CommunityUID: "x", PostUID: "x"})},
		{"delete community", h.DeleteCommunity, httptest.NewRequest(http.MethodDelete, "/community-posts/delete?community_uid=x&post_uid=x", nil)},
		{"list community", h.ListCommunity, httptest.NewRequest(http.MethodGet, "/community-posts/list?community_uid=x", nil)},
		{"suggest post", h.SuggestCommunityPost, postRequest(http.MethodPost, "/community-posts/suggestions", domain.SuggestCommunityPostRequest{CommunityUID: "x"})},
		{"list suggestions", h.ListSuggestedCommunityPosts, httptest.NewRequest(http.MethodGet, "/community-posts/suggestions?community_uid=x", nil)},
		{"approve suggestion", h.ApproveSuggestedCommunityPost, httptest.NewRequest(http.MethodPatch, "/community-posts/suggestions/approve?community_uid=x&post_uid=x", nil)},
		{"reject suggestion", h.RejectSuggestedCommunityPost, httptest.NewRequest(http.MethodDelete, "/community-posts/suggestions/reject?community_uid=x&post_uid=x", nil)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.req.URL.Query().Get("uid") == "" && (test.name == "like" || test.name == "unlike" || test.name == "likers pagination") {
				test.req = mux.SetURLVars(test.req, map[string]string{"uid": map[string]string{"like": "x", "unlike": "x", "likers pagination": validUID}[test.name]})
			}
			w := httptest.NewRecorder()
			test.hit(w, test.req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestPostHandlersCommunityLikesAndReposts(t *testing.T) {
	ctrl := gomock.NewController(t)
	session := sessionmock.NewMockSessionReader(ctrl)
	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).AnyTimes()
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).AnyTimes()
	h := NewPostHandler(postusecase.New(handlerPostRepository{}, sessionusecase.New(session), handlerCommunityAuthorizer{}))
	const communityUID = "550e8400-e29b-41d4-a716-446655440000"
	const postUID = "660e8400-e29b-41d4-a716-446655440000"

	cases := []struct {
		name string
		hit  func(http.ResponseWriter, *http.Request)
		req  *http.Request
		want int
	}{
		{"like", h.Like, mux.SetURLVars(postRequest(http.MethodPut, "/", nil), map[string]string{"uid": postUID}), http.StatusNoContent},
		{"unlike", h.Unlike, mux.SetURLVars(postRequest(http.MethodDelete, "/", nil), map[string]string{"uid": postUID}), http.StatusNoContent},
		{"likers", h.Likers, mux.SetURLVars(postRequest(http.MethodGet, "/", nil), map[string]string{"uid": postUID}), http.StatusOK},
		{"repost", h.Repost, postRequest(http.MethodPost, "/", domain.RepostPostRequest{RepostFromUID: postUID}), http.StatusCreated},
		{"remove repost", h.RemoveRepost, postRequest(http.MethodDelete, "/?repost_from="+postUID, nil), http.StatusOK},
		{"create community", h.CreateCommunity, postRequest(http.MethodPost, "/", domain.CommunityPostRequest{CommunityUID: communityUID}), http.StatusCreated},
		{"update community", h.UpdateCommunity, postRequest(http.MethodPatch, "/", domain.UpdateCommunityPostRequest{CommunityUID: communityUID, PostUID: postUID, PostText: stringPtr("text")}), http.StatusOK},
		{"delete community", h.DeleteCommunity, postRequest(http.MethodDelete, "/?community_uid="+communityUID+"&post_uid="+postUID, nil), http.StatusNoContent},
		{"list community", h.ListCommunity, postRequest(http.MethodGet, "/?community_uid="+communityUID, nil), http.StatusOK},
		{"suggest post", h.SuggestCommunityPost, postRequest(http.MethodPost, "/", domain.SuggestCommunityPostRequest{CommunityUID: communityUID, PostText: stringPtr("text")}), http.StatusCreated},
		{"list suggestions", h.ListSuggestedCommunityPosts, postRequest(http.MethodGet, "/?community_uid="+communityUID, nil), http.StatusOK},
		{"approve suggestion", h.ApproveSuggestedCommunityPost, postRequest(http.MethodPatch, "/?community_uid="+communityUID+"&post_uid="+postUID, nil), http.StatusOK},
		{"reject suggestion", h.RejectSuggestedCommunityPost, postRequest(http.MethodDelete, "/?community_uid="+communityUID+"&post_uid="+postUID, nil), http.StatusNoContent},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			test.hit(w, test.req)
			if w.Code != test.want {
				t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
			}
		})
	}
}
