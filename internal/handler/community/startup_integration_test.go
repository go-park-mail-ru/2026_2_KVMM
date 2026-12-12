package community

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"kvmm/internal/repository"
	communityusecase "kvmm/internal/usecase/community"

	"github.com/jackc/pgx/v5/pgconn"
)

// TestCleanDatabaseApplicationAccess проверяет API и права роли на тестовой базе.
func TestCleanDatabaseApplicationAccess(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set; use an isolated test database as kvmm_app")
	}
	ctx := context.Background()
	pool, err := repository.NewPool(ctx, databaseURL, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var role string
	if err := pool.QueryRow(ctx, "SELECT current_user").Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "kvmm_app" {
		t.Fatalf("test requires kvmm_app, got %q", role)
	}
	t.Logf("current_user: %s", role)

	repo := repository.NewCommunityRepository(pool)
	handler := NewHandler(communityusecase.NewCommunityUseCase(repo, nil, nil))
	response := httptest.NewRecorder()
	handler.Popular(response, httptest.NewRequest(http.MethodGet, "/api/communities/popular?limit=5", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("popular communities: status %d, body %s", response.Code, response.Body.String())
	}
	var body struct {
		Communities []json.RawMessage `json:"communities"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Communities == nil {
		t.Fatalf("invalid communities response: %s, error: %v", response.Body.String(), err)
	}
	t.Logf("GET /api/communities/popular?limit=5: HTTP %d", response.Code)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "CREATE TABLE public.kvmm_permissions_test (id bigint)")
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("CREATE TABLE: expected SQLSTATE 42501, got %v", err)
	}
	t.Logf("CREATE TABLE: permission denied (SQLSTATE %s)", pgErr.Code)
}
