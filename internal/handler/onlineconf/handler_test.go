package onlineconf

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kvmm/internal/domain"
	onlineconfusecase "kvmm/internal/usecase/onlineconf"
	sessionusecase "kvmm/internal/usecase/session"

	"github.com/gorilla/mux"
)

type onlineConfUseCaseStub struct {
	listEntries func(context.Context, string, domain.OnlineConfScope, string) ([]domain.OnlineConfEntry, error)
	createEntry func(context.Context, string, string, domain.CreateOnlineConfEntryRequest) (domain.OnlineConfEntry, error)
	updateEntry func(context.Context, string, string, string, domain.UpdateOnlineConfEntryRequest) (domain.OnlineConfEntry, error)
	checkAccess func(context.Context, string) error
	grantAdmin  func(context.Context, string, string, domain.GrantOnlineConfAdminRequest) (domain.OnlineConfAdmin, error)
	revokeAdmin func(context.Context, string, string, string) error
	listAdmins  func(context.Context, string) ([]domain.OnlineConfAdmin, error)
	evaluate    func(context.Context, string, domain.OnlineConfScope, string, string) (domain.FeatureFlagEvaluationResponse, error)
}

func (s onlineConfUseCaseStub) CheckAccess(ctx context.Context, token string) error {
	if s.checkAccess != nil {
		return s.checkAccess(ctx, token)
	}
	return nil
}
func (s onlineConfUseCaseStub) ListEntries(ctx context.Context, token string, scope domain.OnlineConfScope, query string) ([]domain.OnlineConfEntry, error) {
	if s.listEntries != nil {
		return s.listEntries(ctx, token, scope, query)
	}
	return nil, nil
}
func (s onlineConfUseCaseStub) CreateEntry(ctx context.Context, token, csrf string, req domain.CreateOnlineConfEntryRequest) (domain.OnlineConfEntry, error) {
	if s.createEntry != nil {
		return s.createEntry(ctx, token, csrf, req)
	}
	return domain.OnlineConfEntry{}, nil
}
func (s onlineConfUseCaseStub) UpdateEntry(ctx context.Context, token, csrf, uid string, req domain.UpdateOnlineConfEntryRequest) (domain.OnlineConfEntry, error) {
	if s.updateEntry != nil {
		return s.updateEntry(ctx, token, csrf, uid, req)
	}
	return domain.OnlineConfEntry{}, nil
}

func (s onlineConfUseCaseStub) GrantAdmin(ctx context.Context, token, csrf string, req domain.GrantOnlineConfAdminRequest) (domain.OnlineConfAdmin, error) {
	if s.grantAdmin != nil {
		return s.grantAdmin(ctx, token, csrf, req)
	}
	return domain.OnlineConfAdmin{}, nil
}
func (s onlineConfUseCaseStub) RevokeAdmin(ctx context.Context, token, csrf, profileUID string) error {
	if s.revokeAdmin != nil {
		return s.revokeAdmin(ctx, token, csrf, profileUID)
	}
	return nil
}
func (s onlineConfUseCaseStub) ListAdmins(ctx context.Context, token string) ([]domain.OnlineConfAdmin, error) {
	if s.listAdmins != nil {
		return s.listAdmins(ctx, token)
	}
	return nil, nil
}
func (s onlineConfUseCaseStub) EvaluateFlag(ctx context.Context, token string, scope domain.OnlineConfScope, name, profileUID string) (domain.FeatureFlagEvaluationResponse, error) {
	if s.evaluate != nil {
		return s.evaluate(ctx, token, scope, name, profileUID)
	}
	return domain.FeatureFlagEvaluationResponse{}, nil
}

func onlineConfRequest(method, target, body string) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.AddCookie(&http.Cookie{Name: "session_id", Value: "session"})
	req.Header.Set("X-CSRF-Token", "csrf")
	req.Header.Set("Content-Type", "application/json")
	return req
}

func TestOnlineConfHandlersSuccessAndValidation(t *testing.T) {
	h := NewHandler(onlineConfUseCaseStub{
		listEntries: func(_ context.Context, token string, scope domain.OnlineConfScope, query string) ([]domain.OnlineConfEntry, error) {
			if token != "session" || scope != domain.OnlineConfScopePosts || query != "like" {
				t.Fatalf("unexpected list arguments")
			}
			return []domain.OnlineConfEntry{{UID: "550e8400-e29b-41d4-a716-446655440000", Name: "likes_enabled"}}, nil
		},
		createEntry: func(_ context.Context, token, csrf string, req domain.CreateOnlineConfEntryRequest) (domain.OnlineConfEntry, error) {
			if token != "session" || csrf != "csrf" || req.Name != "max_text_length" {
				t.Fatalf("unexpected create arguments: %+v", req)
			}
			return domain.OnlineConfEntry{UID: "550e8400-e29b-41d4-a716-446655440000", Name: req.Name}, nil
		},
	})

	w := httptest.NewRecorder()
	h.ListEntries(w, onlineConfRequest(http.MethodGet, "/api/onlineconf/admin/entries?scope=posts&q=like", ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "likes_enabled") {
		t.Fatalf("ListEntries() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.CreateEntry(w, onlineConfRequest(http.MethodPost, "/api/onlineconf/admin/entries", `{"scope":"posts","name":"max_text_length","kind":"config","value":50}`))
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), "max_text_length") {
		t.Fatalf("CreateEntry() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.UpdateEntry(w, onlineConfRequest(http.MethodPatch, "/api/onlineconf/admin/entries/not-a-uuid", `{}`))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("UpdateEntry(invalid UID) = %d", w.Code)
	}
	w = httptest.NewRecorder()
	h.CreateEntry(w, onlineConfRequest(http.MethodPost, "/api/onlineconf/admin/entries", "{"))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("CreateEntry(invalid JSON) = %d", w.Code)
	}
}

func TestOnlineConfHandlerErrorsAndRouter(t *testing.T) {
	h := NewHandler(onlineConfUseCaseStub{checkAccess: func(context.Context, string) error { return sessionusecase.ErrUnauthorized }})
	w := httptest.NewRecorder()
	NewRouter(h).ServeHTTP(w, onlineConfRequest(http.MethodGet, "/internal/onlineconf/admin/access", ""))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("Access() = %d", w.Code)
	}
	w = httptest.NewRecorder()
	NewRouter(h).ServeHTTP(w, onlineConfRequest(http.MethodGet, "/metrics", ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "kvmm_http_requests_total") {
		t.Fatalf("Metrics() = %d %s", w.Code, w.Body.String())
	}

	for _, test := range []struct {
		err    error
		status int
	}{
		{sessionusecase.ErrInvalidCSRF, http.StatusForbidden},
		{onlineconfusecase.ErrForbidden, http.StatusForbidden},
		{onlineconfusecase.ErrEntryNotFound, http.StatusNotFound},
		{onlineconfusecase.ErrEntryConflict, http.StatusConflict},
		{onlineconfusecase.ErrInvalidAdmin, http.StatusBadRequest},
		{onlineconfusecase.ErrAdminNotFound, http.StatusNotFound},
		{errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		w = httptest.NewRecorder()
		h.writeError(w, test.err)
		if w.Code != test.status {
			t.Errorf("writeError(%v) = %d, want %d", test.err, w.Code, test.status)
		}
	}

	// var response map[string]string
	// w = httptest.NewRecorder()
	// Health(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	// if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response["status"] != "ok" {
	// 	t.Fatalf("Health() = %q, %v", w.Body.String(), err)
	// }
}

func TestOnlineConfHandlersAdminAndFlagOperations(t *testing.T) {
	const profileUID = "550e8400-e29b-41d4-a716-446655440000"
	updated := false
	h := NewHandler(onlineConfUseCaseStub{
		updateEntry: func(_ context.Context, token, csrf, uid string, request domain.UpdateOnlineConfEntryRequest) (domain.OnlineConfEntry, error) {
			if token != "session" || csrf != "csrf" || uid != profileUID || request.Rollout == nil || *request.Rollout != 50 {
				t.Fatalf("unexpected update request: uid=%q request=%+v", uid, request)
			}
			updated = true
			return domain.OnlineConfEntry{UID: uid, Name: "likes_enabled"}, nil
		},
		grantAdmin: func(_ context.Context, token, csrf string, request domain.GrantOnlineConfAdminRequest) (domain.OnlineConfAdmin, error) {
			if token != "session" || csrf != "csrf" || request.ProfileUID != profileUID {
				t.Fatalf("unexpected grant request: %+v", request)
			}
			return domain.OnlineConfAdmin{ProfileUID: profileUID}, nil
		},
		revokeAdmin: func(_ context.Context, token, csrf, uid string) error {
			if token != "session" || csrf != "csrf" || uid != profileUID {
				t.Fatalf("unexpected revoke request: %q", uid)
			}
			return nil
		},
		listAdmins: func(_ context.Context, token string) ([]domain.OnlineConfAdmin, error) {
			if token != "session" {
				t.Fatalf("unexpected token: %q", token)
			}
			return []domain.OnlineConfAdmin{{ProfileUID: profileUID}}, nil
		},
		evaluate: func(_ context.Context, token string, scope domain.OnlineConfScope, name, uid string) (domain.FeatureFlagEvaluationResponse, error) {
			if token != "session" || scope != domain.OnlineConfScopePosts || name != "likes_enabled" || uid != profileUID {
				t.Fatalf("unexpected evaluation: %q %q %q", scope, name, uid)
			}
			return domain.FeatureFlagEvaluationResponse{Scope: scope, Name: name, ProfileUID: uid, Enabled: true}, nil
		},
	})

	w := httptest.NewRecorder()
	request := mux.SetURLVars(onlineConfRequest(http.MethodPatch, "/api/onlineconf/admin/entries/"+profileUID, `{"rollout":50}`), map[string]string{"uid": profileUID})
	h.UpdateEntry(w, request)
	if w.Code != http.StatusOK || !updated {
		t.Fatalf("UpdateEntry() = %d %s", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	h.GrantAdmin(w, onlineConfRequest(http.MethodPost, "/api/onlineconf/admin/admins", `{"profile_uid":"`+profileUID+`"}`))
	if w.Code != http.StatusCreated {
		t.Fatalf("GrantAdmin() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.ListAdmins(w, onlineConfRequest(http.MethodGet, "/api/onlineconf/admin/admins", ""))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), profileUID) {
		t.Fatalf("ListAdmins() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	request = mux.SetURLVars(onlineConfRequest(http.MethodDelete, "/api/onlineconf/admin/admins/"+profileUID, ""), map[string]string{"profile_uid": profileUID})
	h.RevokeAdmin(w, request)
	if w.Code != http.StatusNoContent {
		t.Fatalf("RevokeAdmin() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	request = mux.SetURLVars(onlineConfRequest(http.MethodGet, "/api/onlineconf/admin/flags/posts/likes_enabled/check?profile_uid="+profileUID, ""), map[string]string{"scope": "posts", "name": "likes_enabled"})
	h.EvaluateFlag(w, request)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"enabled":true`) {
		t.Fatalf("EvaluateFlag() = %d %s", w.Code, w.Body.String())
	}
}

func TestOnlineConfHandlersRejectInvalidAdminInputs(t *testing.T) {
	h := NewHandler(onlineConfUseCaseStub{})
	for _, request := range []*http.Request{
		onlineConfRequest(http.MethodPost, "/api/onlineconf/admin/admins", `{"profile_uid":"bad"}`),
		mux.SetURLVars(onlineConfRequest(http.MethodDelete, "/api/onlineconf/admin/admins/bad", ""), map[string]string{"profile_uid": "bad"}),
		mux.SetURLVars(onlineConfRequest(http.MethodGet, "/api/onlineconf/admin/flags/posts/likes_enabled/check", ""), map[string]string{"scope": "posts", "name": "likes_enabled"}),
	} {
		w := httptest.NewRecorder()
		switch request.Method {
		case http.MethodPost:
			h.GrantAdmin(w, request)
		case http.MethodDelete:
			h.RevokeAdmin(w, request)
		default:
			h.EvaluateFlag(w, request)
		}
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s %s = %d, want 400", request.Method, request.URL.Path, w.Code)
		}
	}
}
