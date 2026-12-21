package httpapi_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
	"google.golang.org/grpc"

	onlineconfv1 "kvmm/api/gen/onlineconf/v1"

	"kvmm/internal/domain"
	"kvmm/internal/handler/posts"
	"kvmm/internal/httpapi"
	postmock "kvmm/internal/mocks/post"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/onlineconfgrpc"
	"kvmm/internal/postsconfig"
	"kvmm/internal/repository"
	postusecase "kvmm/internal/usecase/post"
	sessionusecase "kvmm/internal/usecase/session"
)

type runtimePostRepository struct {
	*postmock.MockpostRepository
	likes int
}

func (r *runtimePostRepository) AttachLikeStats(context.Context, []domain.Post, int64) error {
	return nil
}

func (r *runtimePostRepository) LikeByUUID(context.Context, int64, string) error {
	r.likes++
	return nil
}

func (r *runtimePostRepository) UnlikeByUUID(context.Context, int64, string) error {
	r.likes--
	return nil
}

func (r *runtimePostRepository) ListPostFriendLikers(context.Context, int64, string, string, int) (domain.PostLikersResponse, error) {
	return domain.PostLikersResponse{}, nil
}

type runtimeSnapshotReader struct {
	current  atomic.Pointer[domain.OnlineConfSnapshot]
	frontend atomic.Pointer[domain.OnlineConfSnapshot]
}

func (r *runtimeSnapshotReader) Snapshot(_ context.Context, scope domain.OnlineConfScope) (domain.OnlineConfSnapshot, error) {
	if scope == domain.OnlineConfScopeFrontend {
		if current := r.frontend.Load(); current != nil {
			return *current, nil
		}
		return domain.OnlineConfSnapshot{Scope: scope}, nil
	}
	if scope != domain.OnlineConfScopePosts {
		return domain.OnlineConfSnapshot{}, errors.New("unexpected snapshot scope")
	}
	current := r.current.Load()
	if current == nil {
		return domain.OnlineConfSnapshot{}, errors.New("snapshot unavailable")
	}
	return *current, nil
}

type runtimeCommunityAuthorizer struct{}

func (runtimeCommunityAuthorizer) CommunityIDByUID(context.Context, string) (int64, error) {
	return 11, nil
}

func (runtimeCommunityAuthorizer) AuthorizePostWrite(context.Context, int64, string) (int64, string, error) {
	return 11, "Test community", nil
}

func (r *runtimePostRepository) UpdateCommunityPostByUUID(context.Context, string, int64, repository.UpdatePostParams) (domain.Post, error) {
	return domain.Post{}, nil
}

func (r *runtimePostRepository) DeleteCommunityPostByUUID(context.Context, string, int64) error {
	return errors.New("unexpected community post deletion")
}

func (r *runtimePostRepository) ReadCommunityPostsByUID(context.Context, string, string, int) ([]domain.Post, string, bool, error) {
	return nil, "", false, errors.New("unexpected community posts read")
}

func (r *runtimePostRepository) CreateSuggestedCommunityPost(context.Context, repository.CreateSuggestedCommunityPostParams) (domain.Post, error) {
	return domain.Post{}, errors.New("unexpected suggestion creation")
}

func (r *runtimePostRepository) ReadSuggestedCommunityPosts(context.Context, int64, string, int) ([]domain.Post, string, bool, error) {
	return nil, "", false, errors.New("unexpected suggestions read")
}

func (r *runtimePostRepository) ApproveSuggestedCommunityPost(context.Context, string, int64) (domain.Post, error) {
	return domain.Post{}, errors.New("unexpected suggestion approval")
}

func (r *runtimePostRepository) RejectSuggestedCommunityPost(context.Context, string, int64) error {
	return errors.New("unexpected suggestion rejection")
}

func TestPostsRuntimeIntegration(t *testing.T) {
	upstream := &runtimeSnapshotReader{}
	upstream.current.Store(&domain.OnlineConfSnapshot{
		Scope:   domain.OnlineConfScopePosts,
		Configs: map[string]json.RawMessage{"max_text_length": json.RawMessage("50")},
		Flags: map[string]domain.OnlineConfFlagSnapshot{
			"likes_enabled": {Rollout: 0, IncludeIDs: []int64{42}},
		},
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	const token = "test-token"
	server := grpc.NewServer()
	onlineconfv1.RegisterOnlineConfServiceServer(server, onlineconfgrpc.NewServer(upstream, token))
	go func() { _ = server.Serve(listener) }()
	defer listener.Close()
	defer server.Stop()

	client, err := onlineconfgrpc.Dial(listener.Addr().String(), token)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cache := postsconfig.New(client.Snapshot)
	ctrl := gomock.NewController(t)
	repo := &runtimePostRepository{MockpostRepository: postmock.NewMockpostRepository(ctrl)}
	sessions := sessionmock.NewMockSessionReader(ctrl)
	sessions.EXPECT().Read("test-session").Return(int64(42), "test-csrf", nil).AnyTimes()
	sessions.EXPECT().ValidateCSRF("test-session", "test-csrf").Return(nil).AnyTimes()
	useCase := postusecase.NewWithRuntime(repo, sessionusecase.New(sessions), cache, runtimeCommunityAuthorizer{})
	router := httpapi.NewRouter(httpapi.Dependencies{Posts: posts.NewPostHandler(useCase)})

	request := func(method, path, body string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.AddCookie(&http.Cookie{Name: "session_id", Value: "test-session"})
		req.Header.Set("X-CSRF-Token", "test-csrf")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w
	}
	assertRuntime := func(limit int, enabled bool) {
		t.Helper()
		w := request(http.MethodGet, "/api/posts/runtime", "", http.StatusOK)
		if header := w.Header().Get("Cache-Control"); header != "private, no-store" {
			t.Fatalf("Cache-Control = %q", header)
		}
		var values postsconfig.Values
		if err := json.Unmarshal(w.Body.Bytes(), &values); err != nil || values.MaxTextLength != limit || values.LikesEnabled != enabled {
			t.Fatalf("unexpected runtime response: %s", w.Body)
		}
	}
	assertCode := func(w *httptest.ResponseRecorder, code string) {
		t.Helper()
		var body domain.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.Code != code {
			t.Fatalf("expected error %q, got %s", code, w.Body)
		}
	}

	guest := httptest.NewRecorder()
	router.ServeHTTP(guest, httptest.NewRequest(http.MethodGet, "/api/posts/runtime", nil))
	if guest.Code != http.StatusUnauthorized || guest.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected unauthenticated runtime response: %d %s", guest.Code, guest.Body)
	}

	assertRuntime(256, true)
	if err := cache.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	assertRuntime(50, true)

	const uid = "550e8400-e29b-41d4-a716-446655440000"
	const likePath = "/api/posts/" + uid + "/like"
	exact := strings.Repeat("🙂", 50)
	over := exact + "🙂"
	profileID := int64(42)
	repo.EXPECT().Create(gomock.Any(), repository.CreatePostParams{
		PostText: &exact, AuthorProfileID: &profileID, AttachmentOwnerID: profileID,
	}).Return(domain.Post{}, nil)
	request(http.MethodPost, "/api/posts/create", `{"post_text":"  `+exact+`  "}`, http.StatusCreated)
	assertCode(request(http.MethodPost, "/api/posts/create", `{"post_text":"`+over+`"}`, http.StatusBadRequest), "post_text_too_long")
	assertCode(request(http.MethodPatch, "/api/posts/update", `{"post_uid":"`+uid+`","post_text":"`+over+`"}`, http.StatusBadRequest), "post_text_too_long")
	communityID := int64(11)
	repo.EXPECT().Create(gomock.Any(), repository.CreatePostParams{
		PostText: &exact, AuthorCommunityID: &communityID, AttachmentOwnerID: profileID,
	}).Return(domain.Post{}, nil)
	request(http.MethodPost, "/api/community-posts/create", `{"community_uid":"`+uid+`","post_text":"`+exact+`"}`, http.StatusCreated)
	assertCode(request(http.MethodPost, "/api/community-posts/create", `{"community_uid":"`+uid+`","post_text":"`+over+`"}`, http.StatusBadRequest), "post_text_too_long")
	assertCode(request(http.MethodPatch, "/api/community-posts/update", `{"community_uid":"`+uid+`","post_uid":"`+uid+`","post_text":"`+over+`"}`, http.StatusBadRequest), "post_text_too_long")
	request(http.MethodPut, likePath, "", http.StatusNoContent)

	upstream.current.Store(&domain.OnlineConfSnapshot{
		Scope:   domain.OnlineConfScopePosts,
		Configs: map[string]json.RawMessage{"max_text_length": json.RawMessage("60")},
		Flags: map[string]domain.OnlineConfFlagSnapshot{
			"likes_enabled": {Rollout: 100, ExcludeIDs: []int64{42}},
		},
	})
	upstream.frontend.Store(&domain.OnlineConfSnapshot{
		Scope:   domain.OnlineConfScopeFrontend,
		Configs: map[string]json.RawMessage{"empty_config": json.RawMessage("null")},
		Flags: map[string]domain.OnlineConfFlagSnapshot{
			"demo_banner": {Rollout: 0, IncludeIDs: []int64{42}},
		},
	})
	pollCtx, stopPoll := context.WithCancel(ctx)
	pollDone := make(chan struct{})
	go func() {
		defer close(pollDone)
		cache.Poll(pollCtx, func(err error) { t.Error(err) })
	}()
	defer func() {
		stopPoll()
		<-pollDone
	}()
	deadline := time.Now().Add(20 * time.Second)
	for cache.Values(42).LikesEnabled && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	assertRuntime(60, false)
	var entries map[string]json.RawMessage
	w := request(http.MethodGet, "/api/posts/runtime", "", http.StatusOK)
	if err := json.Unmarshal(w.Body.Bytes(), &entries); err != nil ||
		string(entries["frontend.demo_banner"]) != "true" ||
		string(entries["frontend.empty_config"]) != "null" ||
		string(entries["posts.likes_enabled"]) != "false" {
		t.Fatalf("unexpected scoped runtime: %s", w.Body)
	}
	assertCode(request(http.MethodPut, likePath, "", http.StatusForbidden), "feature_disabled")
	assertCode(request(http.MethodDelete, likePath, "", http.StatusForbidden), "feature_disabled")
	if repo.likes != 1 {
		t.Fatalf("like repository mutations = %d", repo.likes)
	}

	stopPoll()
	<-pollDone

	upstream.current.Store(nil)
	if err := cache.Refresh(ctx); err == nil {
		t.Fatal("expected refresh to fail")
	}
	assertRuntime(60, false)

	upstream.current.Store(&domain.OnlineConfSnapshot{Scope: domain.OnlineConfScopePosts})
	if err := cache.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	assertRuntime(256, true)
}
