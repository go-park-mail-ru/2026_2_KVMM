package search

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kvmm/internal/domain"

	"github.com/elastic/go-elasticsearch/v9"
)

func searchTestHandler(t *testing.T, fn http.HandlerFunc) *Handler {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		fn(w, r)
	}))
	t.Cleanup(server.Close)
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}
	return NewHandler(client)
}

func TestSearchParamsAndClauses(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/api/profiles/search?q=%D0%A1%D0%BC%D0%B8%D1%80%D0%BD%D0%BE%D0%B2+%D0%90%D1%80%D1%82%D1%91%D0%BC&cursor=NQ&limit=5", nil)
	q, from, limit, err := params(request)
	if err != nil || q != "Смирнов Артём" || from != 5 || limit != 5 {
		t.Fatalf("params() = %q, %d, %d, %v", q, from, limit, err)
	}
	for _, target := range []string{"?q=x", "?q=valid&cursor=bad!", "?q=valid&limit=51"} {
		if _, _, _, err := params(httptest.NewRequest(http.MethodGet, "/search"+target, nil)); err == nil {
			t.Errorf("params(%q) error = nil", target)
		}
	}
	if got := normalizeSearchText("Ёлка и ёж"); got != "Елка и еж" {
		t.Fatalf("normalizeSearchText() = %q", got)
	}
	if len(searchTerms("profiles", "Смирнов Артём")) != 2 || searchTerms("communities", "Go") != nil {
		t.Fatalf("searchTerms() returned unexpected clauses")
	}
	clauses := searchClauses("profiles", "a*b")
	body, _ := json.Marshal(clauses)
	if !strings.Contains(string(body), `*a\\*b*`) || !strings.Contains(string(body), "nickname") {
		t.Fatalf("searchClauses() = %s", body)
	}
	if len(searchClauses("communities", "Go")) < 3 {
		t.Fatal("community search clauses are incomplete")
	}
}

func TestSearchProfileAndCommunityHTTP(t *testing.T) {
	h := searchTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/profiles/_search"):
			_, _ = w.Write([]byte(`{"hits":{"hits":[{"_source":{"profile":{"uid":"550e8400-e29b-41d4-a716-446655440000","nickname":"alice"}}}]}}`))
		case strings.Contains(r.URL.Path, "/communities/_search"):
			_, _ = w.Write([]byte(`{"hits":{"hits":[{"_source":{"community":{"uid":"660e8400-e29b-41d4-a716-446655440000","community_name":"Go"}}}]}}`))
		default:
			t.Fatalf("unexpected Elasticsearch request: %s %s", r.Method, r.URL.Path)
		}
	})
	avatar := "/api/media/avatars/alice.png"
	h.ReadProfiles = func(_ context.Context, uids []string) ([]domain.Profile, error) {
		if len(uids) != 1 || uids[0] != "550e8400-e29b-41d4-a716-446655440000" {
			t.Fatalf("ReadProfiles(%v)", uids)
		}
		return []domain.Profile{{UID: uids[0], AvatarURLs: []string{avatar}}}, nil
	}
	w := httptest.NewRecorder()
	h.Profiles(w, httptest.NewRequest(http.MethodGet, "/api/profiles/search?q=alice", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"avatar_url":"/api/media/avatars/alice.png"`) {
		t.Fatalf("Profiles() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.Communities(w, httptest.NewRequest(http.MethodGet, "/api/communities/search?q=go", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"community_name":"Go"`) {
		t.Fatalf("Communities() = %d %s", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	h.Profiles(w, httptest.NewRequest(http.MethodGet, "/api/profiles/search?q=x", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatalf("Profiles(invalid) = %d", w.Code)
	}
}

func TestSearchIndexAndDeleteOperations(t *testing.T) {
	var requests []string
	h := searchTestHandler(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		switch {
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNotFound)
		case strings.Contains(r.URL.Path, "_refresh"):
			w.WriteHeader(http.StatusOK)
		default:
			w.WriteHeader(http.StatusCreated)
		}
	})
	name := "Alice"
	if err := h.IndexProfile(context.Background(), domain.Profile{UID: "550e8400-e29b-41d4-a716-446655440000", Nickname: "alice", ProfileName: &name, AvatarURLs: []string{"/avatar.png"}}); err != nil {
		t.Fatalf("IndexProfile() error = %v", err)
	}
	if err := h.IndexCommunity(context.Background(), domain.Community{UID: "660e8400-e29b-41d4-a716-446655440000", Name: "Go"}); err != nil {
		t.Fatalf("IndexCommunity() error = %v", err)
	}
	if err := h.IndexProfiles(context.Background(), []domain.Profile{{UID: "770e8400-e29b-41d4-a716-446655440000", Nickname: "bob"}}); err != nil {
		t.Fatalf("IndexProfiles() error = %v", err)
	}
	if err := h.ResetIndex(context.Background(), "profiles"); err != nil {
		t.Fatalf("ResetIndex() error = %v", err)
	}
	if err := h.IndexCommunities(context.Background(), []domain.Community{{UID: "660e8400-e29b-41d4-a716-446655440000", Name: "Go"}}); err != nil {
		t.Fatalf("IndexCommunities() error = %v", err)
	}
	if err := h.DeleteDocument(context.Background(), "profiles", "missing"); err != nil {
		t.Fatalf("DeleteDocument() error = %v", err)
	}
	if len(requests) < 4 {
		t.Fatalf("requests = %v", requests)
	}
}
