package community

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	"kvmm/internal/domain"
	communitymock "kvmm/internal/mocks/community"
	sessionmock "kvmm/internal/mocks/session"
	communityusecase "kvmm/internal/usecase/community"
	sessionusecase "kvmm/internal/usecase/session"

	"github.com/gorilla/mux"
)

type communityRepositoryWithPopular struct {
	*communitymock.MockcommunityRepository
	popular domain.CommunityPage
}

func (r *communityRepositoryWithPopular) ListPopular(context.Context, string, int) (domain.CommunityPage, error) {
	return r.popular, nil
}

var communityTestPNG = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}

func communityHandlerRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
	req.Header.Set("X-CSRF-Token", "csrf")
	req.Header.Set("Content-Type", "application/json")
	return req
}

func newCommunityHandler(t *testing.T) (*Handler, *communitymock.MockcommunityRepository, *communitymock.MockcommunityTopicRepository, *sessionmock.MockSessionReader) {
	t.Helper()
	ctrl := gomock.NewController(t)
	communities := communitymock.NewMockcommunityRepository(ctrl)
	topics := communitymock.NewMockcommunityTopicRepository(ctrl)
	sessions := sessionmock.NewMockSessionReader(ctrl)
	useCase := communityusecase.NewCommunityUseCase(communities, sessionusecase.New(sessions), communitymock.NewMocksubscriberProfileReader(ctrl))
	useCase.SetTopicsRepository(topics)
	return NewHandler(useCase), communities, topics, sessions
}

func expectCommunityAuthorization(sessions *sessionmock.MockSessionReader) {
	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	sessions.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
}

func TestCommunityHandlersSuccessfulRequests(t *testing.T) {
	h, communities, topics, sessions := newCommunityHandler(t)
	expectCommunityAuthorization(sessions)
	communities.EXPECT().Create(gomock.Any(), int64(7), domain.CreateCommunityRequest{Name: "Go", Bio: "Сообщество"}).Return(domain.Community{UID: "550e8400-e29b-41d4-a716-446655440000", Name: "Go"}, nil)
	w := httptest.NewRecorder()
	h.Create(w, communityHandlerRequest(http.MethodPost, "/api/communities", `{"community_name":" Go ","bio":" Сообщество "}`))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"community_name":"Go"`) {
		t.Fatalf("Create() = %d %s", w.Code, w.Body.String())
	}

	communities.EXPECT().List(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000", 2).Return(domain.CommunityPage{Communities: []domain.Community{{Name: "Go"}}}, nil)
	w = httptest.NewRecorder()
	h.List(w, communityHandlerRequest(http.MethodGet, "/api/communities?cursor=550e8400-e29b-41d4-a716-446655440000&limit=2", ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"communities"`) {
		t.Fatalf("List() = %d %s", w.Code, w.Body.String())
	}

	expectCommunityAuthorization(sessions)
	topics.EXPECT().Create(gomock.Any(), int64(7), "550e8400-e29b-41d4-a716-446655440000", "Go").Return(domain.CommunityTopic{Name: "Go"}, nil)
	w = httptest.NewRecorder()
	req := communityHandlerRequest(http.MethodPost, "/api/communities/550e8400-e29b-41d4-a716-446655440000/topics", `{"name":" Go "}`)
	req = mux.SetURLVars(req, map[string]string{"uid": "550e8400-e29b-41d4-a716-446655440000"})
	h.AddTopic(w, req)
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"name":"Go"`) {
		t.Fatalf("AddTopic() = %d %s", w.Code, w.Body.String())
	}
}

func TestCommunityHandlerValidationAndErrors(t *testing.T) {
	h, _, _, _ := newCommunityHandler(t)
	w := httptest.NewRecorder()
	h.List(w, communityHandlerRequest(http.MethodGet, "/api/communities?limit=51", ""))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("List(invalid pagination) = %d", w.Code)
	}
	w = httptest.NewRecorder()
	req := mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/api/communities/x", ""), map[string]string{"uid": "x"})
	h.Read(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Read(invalid UID) = %d", w.Code)
	}
	w = httptest.NewRecorder()
	tooLong := strings.Repeat("q", 129)
	req = mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/api/communities/550e8400-e29b-41d4-a716-446655440000/members?q="+tooLong, ""), map[string]string{"uid": "550e8400-e29b-41d4-a716-446655440000"})
	h.ListMembers(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("ListMembers(long query) = %d", w.Code)
	}

	for _, test := range []struct {
		err    error
		status int
	}{
		{communityusecase.ErrUnauthorized, http.StatusUnauthorized},
		{communityusecase.ErrInvalidCSRF, http.StatusForbidden},
		{communityusecase.ErrCommunityForbidden, http.StatusForbidden},
		{communityusecase.ErrCommunityNotFound, http.StatusNotFound},
		{communityusecase.ErrCommunityConflict, http.StatusConflict},
		{communityusecase.ErrInvalidCommunity, http.StatusBadRequest},
		{communityusecase.ErrCommunityTopicLimit, http.StatusConflict},
		{errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		w = httptest.NewRecorder()
		h.writeError(w, test.err)
		if w.Code != test.status {
			t.Errorf("writeError(%v) = %d, want %d", test.err, w.Code, test.status)
		}
	}
}

func TestCommunityHandlersMembershipAndTopics(t *testing.T) {
	const communityUID = "550e8400-e29b-41d4-a716-446655440000"
	const topicUID = "660e8400-e29b-41d4-a716-446655440000"
	h, communities, topics, sessions := newCommunityHandler(t)

	communities.EXPECT().Read(gomock.Any(), communityUID).Return(domain.Community{UID: communityUID, Name: "Go"}, nil)
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/communities/"+communityUID, nil)
	request = mux.SetURLVars(request, map[string]string{"uid": communityUID})
	h.Read(w, request)
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("Read() = %d, headers=%v", w.Code, w.Header())
	}

	expectCommunityAuthorization(sessions)
	name := "Rust"
	communities.EXPECT().Update(gomock.Any(), int64(7), communityUID, gomock.Any()).DoAndReturn(func(_ context.Context, _ int64, _ string, request domain.UpdateCommunityRequest) (domain.Community, error) {
		if request.Name == nil || *request.Name != name {
			t.Fatalf("unexpected update request: %+v", request)
		}
		return domain.Community{UID: communityUID, Name: name}, nil
	})
	w = httptest.NewRecorder()
	request = communityHandlerRequest(http.MethodPatch, "/api/communities/"+communityUID, `{"community_name":" Rust "}`)
	request = mux.SetURLVars(request, map[string]string{"uid": communityUID})
	h.Update(w, request)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"community_name":"Rust"`) {
		t.Fatalf("Update() = %d %s", w.Code, w.Body.String())
	}

	expectCommunityAuthorization(sessions)
	communities.EXPECT().Subscribe(gomock.Any(), int64(7), communityUID).Return(nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodPost, "/", ""), map[string]string{"uid": communityUID})
	h.Subscribe(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("Subscribe() = %d", w.Code)
	}

	expectCommunityAuthorization(sessions)
	communities.EXPECT().Unsubscribe(gomock.Any(), int64(7), communityUID).Return(nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodDelete, "/", ""), map[string]string{"uid": communityUID})
	h.Unsubscribe(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("Unsubscribe() = %d", w.Code)
	}

	expectCommunityAuthorization(sessions)
	communities.EXPECT().AssignAdmin(gomock.Any(), int64(7), topicUID, communityUID, true).Return(nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodPost, "/", `{"profile_uid":"`+topicUID+`"}`), map[string]string{"uid": communityUID})
	h.AssignAdmin(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("AssignAdmin() = %d", w.Code)
	}

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	communities.EXPECT().MembershipRole(gomock.Any(), communityUID, int64(7)).Return("owner", nil)
	communities.EXPECT().ListAdmins(gomock.Any(), communityUID, "", 10).Return(domain.CommunityAdminsPage{}, nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/", ""), map[string]string{"uid": communityUID})
	h.ListAdmins(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("ListAdmins() = %d", w.Code)
	}

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	communities.EXPECT().MembershipRole(gomock.Any(), communityUID, int64(7)).Return("admin", nil)
	communities.EXPECT().ListMembers(gomock.Any(), communityUID, int64(7), "go", "", 10).Return(domain.CommunityMembersPage{}, nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/?q=go", ""), map[string]string{"uid": communityUID})
	h.ListMembers(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("ListMembers() = %d", w.Code)
	}

	topics.EXPECT().List(gomock.Any(), communityUID).Return(domain.CommunityTopicsResponse{CommunityUID: communityUID}, nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/", ""), map[string]string{"uid": communityUID})
	h.Topics(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("Topics() = %d", w.Code)
	}

	expectCommunityAuthorization(sessions)
	topics.EXPECT().Delete(gomock.Any(), int64(7), communityUID, topicUID).Return(nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodDelete, "/", ""), map[string]string{"uid": communityUID, "topic_uid": topicUID})
	h.DeleteTopic(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("DeleteTopic() = %d", w.Code)
	}
}

func TestCommunityHandlersRemainingPublicAndOwnerOperations(t *testing.T) {
	const communityUID = "550e8400-e29b-41d4-a716-446655440000"
	ctrl := gomock.NewController(t)
	communities := &communityRepositoryWithPopular{
		MockcommunityRepository: communitymock.NewMockcommunityRepository(ctrl),
		popular:                 domain.CommunityPage{Communities: []domain.Community{{UID: communityUID, Name: "Popular"}}},
	}
	topics := communitymock.NewMockcommunityTopicRepository(ctrl)
	profiles := communitymock.NewMocksubscriberProfileReader(ctrl)
	sessions := sessionmock.NewMockSessionReader(ctrl)
	useCase := communityusecase.NewCommunityUseCase(communities, sessionusecase.New(sessions), profiles)
	useCase.SetTopicsRepository(topics)
	h := NewHandler(useCase)

	w := httptest.NewRecorder()
	h.Popular(w, communityHandlerRequest(http.MethodGet, "/?limit=3", ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Popular") {
		t.Fatalf("Popular() = %d %s", w.Code, w.Body.String())
	}

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	communities.EXPECT().ListSubscriptions(gomock.Any(), int64(7), "", 10).Return(domain.CommunityPage{}, nil)
	w = httptest.NewRecorder()
	h.Subscriptions(w, communityHandlerRequest(http.MethodGet, "/", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("Subscriptions() = %d", w.Code)
	}

	profiles.EXPECT().GetProfileIDByUID(gomock.Any(), communityUID).Return(int64(9), nil)
	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	communities.EXPECT().ListVisibleSubscriptions(gomock.Any(), communityUID, int64(9), int64(7), "", "", 10).Return(domain.CommunityPage{}, nil)
	w = httptest.NewRecorder()
	request := mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/", ""), map[string]string{"profile_uid": communityUID})
	h.ProfileSubscriptions(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("ProfileSubscriptions() = %d", w.Code)
	}

	communities.EXPECT().CommunityIDByUID(gomock.Any(), communityUID).Return(int64(11), nil)
	communities.EXPECT().ListSubscriberIDs(gomock.Any(), int64(11), "", 10).Return([]int64{9}, "", false, nil)
	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	profiles.EXPECT().GetVisibleProfilesByIDs(gomock.Any(), []int64{9}, int64(7), "").Return([]domain.VisibleProfile{{Profile: domain.Profile{ID: 9, UID: communityUID, Nickname: "alice"}}}, nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodGet, "/", ""), map[string]string{"uid": communityUID})
	h.Subscribers(w, request)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "alice") {
		t.Fatalf("Subscribers() = %d %s", w.Code, w.Body.String())
	}

	expectCommunityAuthorization(sessions)
	communities.EXPECT().Delete(gomock.Any(), int64(7), communityUID).Return(nil)
	w = httptest.NewRecorder()
	request = mux.SetURLVars(communityHandlerRequest(http.MethodDelete, "/", ""), map[string]string{"uid": communityUID})
	h.Delete(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("Delete() = %d", w.Code)
	}

	expectCommunityAuthorization(sessions)
	communities.EXPECT().CreateAvatar(gomock.Any(), int64(7), communityUID, gomock.Any()).DoAndReturn(func(_ context.Context, _ int64, _ string, request domain.UploadAvatarRequest) (domain.Avatar, error) {
		if !bytes.Equal(request.Data, communityTestPNG) {
			t.Fatalf("unexpected avatar data: %v", request.Data)
		}
		return domain.Avatar{UID: communityUID, URL: "/api/media/avatars/a.png"}, nil
	})
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("avatar", "avatar.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write(communityTestPNG); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodPost, "/", &body)
	request.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
	request.Header.Set("X-CSRF-Token", "csrf")
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request = mux.SetURLVars(request, map[string]string{"uid": communityUID})
	h.UploadAvatar(w, request)
	if w.Code != http.StatusCreated {
		t.Fatalf("UploadAvatar() = %d %s", w.Code, w.Body.String())
	}
}
