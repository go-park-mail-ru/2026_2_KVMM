package profile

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
	profilemock "kvmm/internal/mocks/profile"
	sessionmock "kvmm/internal/mocks/session"
	"kvmm/internal/repository"
	profileusecase "kvmm/internal/usecase/profile"
	sessionusecase "kvmm/internal/usecase/session"

	"github.com/gorilla/mux"
)

type profileRepositoryWithPopular struct {
	*profilemock.MockprofileRepository
	*profilemock.MockpopularProfilesRepository
}

func profileRequest(method, path string, body *bytes.Buffer) *http.Request {
	var request *http.Request
	if body == nil {
		request = httptest.NewRequest(method, path, nil)
	} else {
		request = httptest.NewRequest(method, path, body)
	}
	request.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
	request.Header.Set("X-CSRF-Token", "csrf")
	return request
}

func TestProfileHandlers(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	h := NewProfileHandler(profileusecase.New(profiles, avatars, sessionusecase.New(session)))
	ctx := gomock.Any()

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(4)
	session.EXPECT().ValidateCSRF("session", "csrf").Return(nil).Times(3)
	profiles.EXPECT().Update(ctx, int64(7), gomock.Any()).Return(domain.Profile{ID: 7}, nil)
	avatars.EXPECT().List(ctx, int64(7)).Return(domain.AvatarsResponse{Avatars: []domain.Avatar{{ID: 1}}}, nil)
	avatars.EXPECT().DeleteByUID(ctx, int64(7), "550e8400-e29b-41d4-a716-446655440000").Return(nil)
	avatars.EXPECT().Create(ctx, int64(7), gomock.Any()).Return(domain.Avatar{ID: 1}, nil)

	w := httptest.NewRecorder()
	h.Update(w, profileRequest(http.MethodPatch, "/api/profile/update", bytes.NewBufferString(`{"profile_name":"Alice"}`)))
	if w.Code != http.StatusOK {
		t.Fatalf("Update() status = %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.ListAvatars(w, profileRequest(http.MethodGet, "/api/profile/avatars", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("ListAvatars() status = %d", w.Code)
	}
	request := profileRequest(http.MethodDelete, "/api/profile/avatars/550e8400-e29b-41d4-a716-446655440000", nil)
	request.SetPathValue("uid", "550e8400-e29b-41d4-a716-446655440000")
	w = httptest.NewRecorder()
	h.DeleteAvatar(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("DeleteAvatar() status = %d", w.Code)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("avatar", "avatar.png")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("image"))
	_ = writer.Close()
	request = profileRequest(http.MethodPost, "/api/profile/avatar", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	w = httptest.NewRecorder()
	h.UploadAvatar(w, request)
	if w.Code != http.StatusCreated {
		t.Fatalf("UploadAvatar() status = %d", w.Code)
	}
}

func TestProfileFindHandler(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	session := sessionmock.NewMockSessionReader(ctrl)
	h := NewProfileHandler(profileusecase.New(
		profiles,
		avatars,
		sessionusecase.New(session),
	))

	session.EXPECT().Read("session").Return(int64(7), "csrf", nil).Times(2)
	profiles.EXPECT().ProjectPublicProfile(gomock.Any(), gomock.Any(), int64(7), "").DoAndReturn(func(_ context.Context, p domain.Profile, _ int64, _ string) (domain.Profile, error) { return p, nil }).Times(2)
	profiles.EXPECT().ReadByLogin(gomock.Any(), "alice").Return(domain.Profile{
		ID:       1,
		Nickname: "alice",
	}, nil)
	avatars.EXPECT().List(gomock.Any(), int64(1)).Return(domain.AvatarsResponse{
		Avatars: []domain.Avatar{{ID: 11, URL: "/api/media/avatars/new.png"}},
	}, nil).Times(2)

	w := httptest.NewRecorder()
	request := profileRequest(http.MethodGet, "/api/profiles/find?login=alice", nil)
	request.Header.Del("X-CSRF-Token")
	h.Find(w, request)
	if w.Code != http.StatusOK {
		t.Fatalf("Find() status = %d", w.Code)
	}
	if body := w.Body.String(); !strings.Contains(body, `"nickname":"alice"`) {
		t.Fatalf("Find() body = %s", body)
	}
	if body := w.Body.String(); !strings.Contains(body, `"avatar_urls":["/api/media/avatars/new.png"]`) {
		t.Fatalf("Find() avatar body = %s", body)
	}

	w = httptest.NewRecorder()
	request = profileRequest(http.MethodGet, "/api/profiles/find?profile_id=1", nil)
	request.Header.Del("X-CSRF-Token")
	h.Find(w, request)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Find(profile_id) status = %d, want bad request", w.Code)
	}

	profiles.EXPECT().SearchByUUID(gomock.Any(), "550e8400-e29b-41d4-a716-446655440000").Return(domain.Profile{
		ID:       1,
		Nickname: "alice",
		UID:      "550e8400-e29b-41d4-a716-446655440000",
	}, nil)
	w = httptest.NewRecorder()
	request = profileRequest(http.MethodGet, "/api/profiles/find?uid=550e8400-e29b-41d4-a716-446655440000", nil)
	request.Header.Del("X-CSRF-Token")
	h.Find(w, request)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"uid":"550e8400-e29b-41d4-a716-446655440000"`) {
		t.Fatalf("Find(uid) status = %d body = %s", w.Code, w.Body.String())
	}
}

func TestProfileHandlerValidationAndErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	h := NewProfileHandler(profileusecase.New(profilemock.NewMockprofileRepository(ctrl), profilemock.NewMockavatarRepository(ctrl), sessionusecase.New(sessionmock.NewMockSessionReader(ctrl))))
	w := httptest.NewRecorder()
	h.Update(w, profileRequest(http.MethodPatch, "/api/profile/update", bytes.NewBufferString(`{}`)))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty update status = %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.Update(w, profileRequest(http.MethodPatch, "/api/profile/update", bytes.NewBufferString(`{"birthday":"1905-01-01"}`)))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "age must be between 14 and 120 years") {
		t.Fatalf("out-of-range birthday status = %d body = %s", w.Code, w.Body.String())
	}
	request := profileRequest(http.MethodDelete, "/api/profile/avatars/bad", nil)
	request.SetPathValue("uid", "bad")
	w = httptest.NewRecorder()
	h.DeleteAvatar(w, request)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid avatar id status = %d", w.Code)
	}
	for _, test := range []struct {
		err    error
		status int
	}{
		{profileusecase.ErrUnauthorized, http.StatusUnauthorized},
		{profileusecase.ErrInvalidCSRF, http.StatusForbidden},
		{profileusecase.ErrAvatarLimit, http.StatusConflict},
		{profileusecase.ErrAvatarNotFound, http.StatusNotFound},
		{profileusecase.ErrInvalidAvatar, http.StatusBadRequest},
		{repository.ErrProfileConflict, http.StatusInternalServerError},
	} {
		w = httptest.NewRecorder()
		h.writeAvatarError(w, test.err)
		if w.Code != test.status {
			t.Errorf("writeAvatarError(%v) status = %d", test.err, w.Code)
		}
	}
}

func TestProfileInterestHandlers(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	avatars := profilemock.NewMockavatarRepository(ctrl)
	interests := profilemock.NewMockinterestRepository(ctrl)
	sessions := sessionmock.NewMockSessionReader(ctrl)
	h := NewProfileHandler(profileusecase.New(profiles, avatars, sessionusecase.New(sessions), interests))
	uid := "550e8400-e29b-41d4-a716-446655440000"

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	interests.EXPECT().ListVisible(gomock.Any(), uid, int64(7), "").Return(domain.ProfileInterestsResponse{ProfileUID: uid, Interests: []domain.Interest{{Name: "Go"}}}, nil)
	w := httptest.NewRecorder()
	req := mux.SetURLVars(profileRequest(http.MethodGet, "/api/profiles/"+uid+"/interests", nil), map[string]string{"uid": uid})
	h.Interests(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"name":"Go"`) {
		t.Fatalf("Interests() = %d %s", w.Code, w.Body.String())
	}

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	sessions.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	interests.EXPECT().Create(gomock.Any(), int64(7), "Go").Return(domain.Interest{UID: uid, Name: "Go"}, nil)
	w = httptest.NewRecorder()
	h.AddInterest(w, profileRequest(http.MethodPost, "/api/profile/interests", bytes.NewBufferString(`{"name":" Go "}`)))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"name":"Go"`) {
		t.Fatalf("AddInterest() = %d %s", w.Code, w.Body.String())
	}

	sessions.EXPECT().Read("session").Return(int64(7), "csrf", nil)
	sessions.EXPECT().ValidateCSRF("session", "csrf").Return(nil)
	interests.EXPECT().Delete(gomock.Any(), int64(7), uid).Return(nil)
	w = httptest.NewRecorder()
	req = mux.SetURLVars(profileRequest(http.MethodDelete, "/api/profile/interests/"+uid, nil), map[string]string{"uid": uid})
	h.DeleteInterest(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("DeleteInterest() = %d", w.Code)
	}
}

func TestProfileInterestHandlerValidationAndErrors(t *testing.T) {
	ctrl := gomock.NewController(t)
	h := NewProfileHandler(profileusecase.New(profilemock.NewMockprofileRepository(ctrl), profilemock.NewMockavatarRepository(ctrl), sessionusecase.New(sessionmock.NewMockSessionReader(ctrl)), profilemock.NewMockinterestRepository(ctrl)))
	w := httptest.NewRecorder()
	h.AddInterest(w, profileRequest(http.MethodPost, "/api/profile/interests", bytes.NewBufferString("{")))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("AddInterest(invalid JSON) = %d", w.Code)
	}
	w = httptest.NewRecorder()
	req := mux.SetURLVars(profileRequest(http.MethodGet, "/api/profiles/x/interests", nil), map[string]string{"uid": "x"})
	h.Interests(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Interests(invalid UID) = %d", w.Code)
	}
	for _, test := range []struct {
		err    error
		status int
	}{
		{profileusecase.ErrUnauthorized, http.StatusUnauthorized},
		{profileusecase.ErrInvalidCSRF, http.StatusForbidden},
		{profileusecase.ErrInterestNotFound, http.StatusNotFound},
		{profileusecase.ErrInvalidInterest, http.StatusBadRequest},
		{profileusecase.ErrInterestLimit, http.StatusConflict},
		{profileusecase.ErrInterestConflict, http.StatusConflict},
		{errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		w = httptest.NewRecorder()
		h.writeInterestError(w, test.err)
		if w.Code != test.status {
			t.Errorf("writeInterestError(%v) = %d, want %d", test.err, w.Code, test.status)
		}
	}
}

func TestProfilePopularHandler(t *testing.T) {
	ctrl := gomock.NewController(t)
	profiles := profilemock.NewMockprofileRepository(ctrl)
	popular := profilemock.NewMockpopularProfilesRepository(ctrl)
	h := NewProfileHandler(profileusecase.New(
		profileRepositoryWithPopular{MockprofileRepository: profiles, MockpopularProfilesRepository: popular},
		profilemock.NewMockavatarRepository(ctrl),
		sessionusecase.New(sessionmock.NewMockSessionReader(ctrl)),
	))

	const cursor = "550e8400-e29b-41d4-a716-446655440000"
	popular.EXPECT().ListPopular(gomock.Any(), cursor, 3).Return([]domain.Profile{{ID: 1, UID: "profile", Nickname: "alice"}}, "", true, nil)
	w := httptest.NewRecorder()
	h.Popular(w, httptest.NewRequest(http.MethodGet, "/api/profiles/popular?cursor="+cursor+"&limit=3", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"has_more":true`) {
		t.Fatalf("Popular() = %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	h.Popular(w, httptest.NewRequest(http.MethodGet, "/api/profiles/popular?cursor=not-a-uuid", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Popular(invalid pagination) = %d", w.Code)
	}

	hWithoutPopular := NewProfileHandler(profileusecase.New(
		profilemock.NewMockprofileRepository(ctrl),
		profilemock.NewMockavatarRepository(ctrl),
		sessionusecase.New(sessionmock.NewMockSessionReader(ctrl)),
	))
	w = httptest.NewRecorder()
	hWithoutPopular.Popular(w, httptest.NewRequest(http.MethodGet, "/api/profiles/popular", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("Popular(unavailable) = %d", w.Code)
	}
}
