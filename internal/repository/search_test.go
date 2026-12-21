package repository

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"kvmm/internal/domain"

	"github.com/elastic/go-elasticsearch/v9"
)

func TestSearchClauses(t *testing.T) {
	if got := normalizeSearchText("Ёлка и ёж"); got != "Елка и еж" {
		t.Fatalf("normalizeSearchText() = %q", got)
	}
	if len(searchTerms("profiles", "Смирнов Артём")) != 2 || searchTerms("communities", "Go") != nil {
		t.Fatal("unexpected search terms")
	}
	body, err := json.Marshal(searchClauses("profiles", "a*b"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `*a\\*b*`) || !strings.Contains(string(body), "nickname") {
		t.Fatalf("searchClauses() = %s", body)
	}
	if len(searchClauses("communities", "Go")) < 3 {
		t.Fatal("community search clauses are incomplete")
	}
}

type searchTransport func(*http.Request) (*http.Response, error)

func (f searchTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestSearchRepositoryWithMockTransport(t *testing.T) {
	status := 200
	body := `{"hits":{"hits":[{"_source":{"profile":{"uid":"1","nickname":"alice"}}},{"_source":{"profile":{"uid":"2","nickname":"bob"}}}]}}`
	var lastPath, lastBody string
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{"http://example.test"}, DisableRetry: true, Transport: searchTransport(func(r *http.Request) (*http.Response, error) {
		lastPath = r.URL.Path
		if r.Body != nil {
			b, _ := io.ReadAll(r.Body)
			lastBody = string(b)
		}
		return &http.Response{StatusCode: status, Header: http.Header{"X-Elastic-Product": []string{"Elasticsearch"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	repo := NewSearchRepository(client)
	ctx := context.Background()
	profiles, next, more, err := repo.SearchProfiles(ctx, "alice", 0, 1)
	if err != nil || len(profiles) != 1 || profiles[0].Nickname != "alice" || !more || next == "" || !strings.Contains(lastPath, "profiles/_search") {
		t.Fatalf("profiles=%v next=%s more=%v err=%v", profiles, next, more, err)
	}
	body = `{"hits":{"hits":[{"_source":{"community":{"uid":"c","community_name":"Go"}}}]}}`
	communities, _, _, err := repo.SearchCommunities(ctx, "go", 0, 5)
	if err != nil || len(communities) != 1 || communities[0].Name != "Go" {
		t.Fatalf("communities=%v err=%v", communities, err)
	}
	body = `{}`
	email := "private@example.com"
	if err = repo.IndexProfile(ctx, domain.Profile{UID: "uid", Nickname: "alice", Email: &email}); err != nil || strings.Contains(lastBody, email) || !strings.Contains(lastBody, "alice") {
		t.Fatalf("index err=%v body=%s", err, lastBody)
	}
	if err = repo.IndexCommunities(ctx, []domain.Community{{UID: "c", Name: "Go"}}); err != nil || !strings.Contains(lastPath, "_refresh") {
		t.Fatalf("batch err=%v path=%s", err, lastPath)
	}
	status = 404
	if err = repo.ResetIndex(ctx, "profiles"); err != nil {
		t.Fatalf("reset missing=%v", err)
	}
	if err = repo.DeleteDocument(ctx, "profiles", "uid"); err != nil {
		t.Fatalf("delete missing=%v", err)
	}
	status = 500
	body = `{"error":"unavailable"}`
	if _, _, _, err = repo.SearchProfiles(ctx, "q", 0, 1); err == nil {
		t.Fatal("search failure ignored")
	}
	if err = repo.IndexCommunity(ctx, domain.Community{UID: "c"}); err == nil {
		t.Fatal("index failure ignored")
	}
	if err = repo.ResetIndex(ctx, "profiles"); err == nil {
		t.Fatal("reset failure ignored")
	}
}
