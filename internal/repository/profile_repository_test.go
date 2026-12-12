package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func newMockPool(t *testing.T) pgxmock.PgxPoolIface {
	t.Helper()
	mock, err := pgxmock.NewPool()
	if err != nil {
		t.Fatalf("pgxmock.NewPool() error = %v", err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unmet database expectations: %v", err)
		}
		mock.Close()
	})
	return mock
}

func queryPattern(query string) string {
	return regexp.QuoteMeta(query)
}

func TestProfileLoginUsesSQLParameters(t *testing.T) {
	for _, login := range []string{"alice", "O'Brien", "' OR 1=1 --"} {
		t.Run(login, func(t *testing.T) {
			mock := newMockPool(t)
			mock.ExpectQuery(queryPattern(readProfileByLoginQuery)).
				WithArgs(login).
				WillReturnError(pgx.ErrNoRows)
			_, err := NewProfileRepository(mock).ReadByLogin(context.Background(), login)
			if !errors.Is(err, ErrProfileNotFound) {
				t.Fatalf("ReadByLogin(%q) error = %v", login, err)
			}
		})
	}
}

func TestPostgresPoolAndParameterizedSearchIntegration(t *testing.T) {
	databaseURL := os.Getenv("POSTGRES_TEST_URL")
	if databaseURL == "" {
		t.Skip("POSTGRES_TEST_URL is not set")
	}
	t.Setenv("POSTGRES_POOL_MAX_CONNS", "1")
	t.Setenv("POSTGRES_POOL_ACQUIRE_TIMEOUT", "100ms")
	ctx := context.Background()
	pool, err := NewPool(ctx, databaseURL, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	profileTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer profileTx.Rollback(ctx)
	var nickname string
	if err := profileTx.QueryRow(ctx, `INSERT INTO profile(nickname, password_hash)
		VALUES ('sqltest_' || substring(gen_random_uuid()::text, 1, 24), $1)
		RETURNING nickname`, "test").Scan(&nickname); err != nil {
		t.Fatal(err)
	}
	for _, login := range []string{"O'Brien", "' OR 1=1 --"} {
		if _, err := NewProfileRepository(profileTx).ReadByLogin(ctx, login); !errors.Is(err, ErrProfileNotFound) {
			t.Fatalf("unexpected result for %q: %v", login, err)
		}
	}
	if _, err := NewProfileRepository(profileTx).ReadByLogin(ctx, nickname); err != nil {
		t.Fatal(err)
	}
	if err := profileTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if _, err := pool.Exec(ctx, "SELECT 1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("acquire error = %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("pool acquisition timeout took too long")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "SELECT 1"); err != nil {
		t.Fatal(err)
	}
}

func profileRows(id int64, nickname string, passwordHash ...string) *pgxmock.Rows {
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	row := pgxmock.NewRows([]string{
		"id", "nickname", "email", "phone_number", "profile_name", "surname",
		"patronymic", "gender", "birthday", "bio", "city", "education", "workplace",
		"created_at", "updated_at", "deleted_at", "uid",
	})
	values := []any{
		id, nickname, "user@example.com", nil, "User", "Example", nil, "male", nil,
		"bio", nil, nil, nil, createdAt, nil, nil, pgtype.UUID{Bytes: [16]byte{1}, Valid: true},
	}
	if len(passwordHash) > 0 {
		return pgxmock.NewRows([]string{
			"id", "nickname", "email", "phone_number", "profile_name", "surname",
			"patronymic", "gender", "birthday", "bio", "city", "education", "workplace",
			"created_at", "updated_at", "deleted_at", "uid", "password_hash",
		}).AddRow(append(values, passwordHash[0])...)
	}
	return row.AddRow(values...)
}

func profileRowsWithAvatar(id int64, nickname, avatarURL string) *pgxmock.Rows {
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	return pgxmock.NewRows([]string{
		"id", "nickname", "email", "phone_number", "profile_name", "surname",
		"patronymic", "gender", "birthday", "bio", "city", "education", "workplace",
		"created_at", "updated_at", "deleted_at", "uid", "avatar_url",
	}).AddRow(
		id, nickname, "user@example.com", nil, "User", "Example", nil, "male", nil,
		"bio", nil, nil, nil, createdAt, nil, nil, pgtype.UUID{Bytes: [16]byte{byte(id)}, Valid: true}, avatarURL,
	)
}

func TestProfileRepositoryCRUD(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewProfileRepository(mock)

	mock.ExpectQuery(queryPattern(createProfileQuery)).
		WithArgs("alice", "alice@example.com", "hash").
		WillReturnRows(profileRows(1, "alice"))
	created, err := repository.Create(ctx, CreateProfileParams{
		Nickname:     " alice ",
		Email:        stringPointer(" alice@example.com "),
		PasswordHash: "hash",
	})
	if err != nil || created.ID != 1 || created.Nickname != "alice" {
		t.Fatalf("Create() = %+v, %v", created, err)
	}

	mock.ExpectQuery(queryPattern(readProfileByIDQuery)).
		WithArgs(int64(1)).
		WillReturnRows(profileRows(1, "alice"))
	if profile, err := repository.ReadByID(ctx, 1); err != nil || profile.ID != 1 {
		t.Fatalf("ReadByID() = %+v, %v", profile, err)
	}

	mock.ExpectQuery(queryPattern(searchProfileByUUIDQuery)).
		WithArgs("550e8400-e29b-41d4-a716-446655440000").
		WillReturnRows(profileRows(1, "alice"))
	if profile, err := repository.SearchByUUID(ctx, "550e8400-e29b-41d4-a716-446655440000"); err != nil || profile.UID == "" {
		t.Fatalf("SearchByUUID() = %+v, %v", profile, err)
	}

	mock.ExpectQuery(queryPattern(readProfileByLoginQuery)).
		WithArgs("alice").
		WillReturnRows(profileRows(1, "alice"))
	if profile, err := repository.ReadByLogin(ctx, " alice "); err != nil || profile.Nickname != "alice" {
		t.Fatalf("ReadByLogin() = %+v, %v", profile, err)
	}

	mock.ExpectQuery(queryPattern(readByLoginAuthQuery)).
		WithArgs("alice").
		WillReturnRows(profileRows(1, "alice", "hash"))
	authProfile, err := repository.ReadByLoginAuth(ctx, " alice ")
	if err != nil || authProfile.PasswordHash != "hash" {
		t.Fatalf("ReadByLoginAuth() = %+v, %v", authProfile, err)
	}

	newNickname := "alice_new"
	newEmail := "new@example.com"
	updateQuery := fmt.Sprintf(
		updateProfileQuery,
		"nickname = $1, email = $2, updated_at = NOW()",
		3,
	)
	mock.ExpectQuery(queryPattern(updateQuery)).
		WithArgs(newNickname, newEmail, int64(1)).
		WillReturnRows(profileRows(1, "alice_new"))
	updated, err := repository.Update(ctx, 1, UpdateProfileParams{
		Nickname: &newNickname,
		Email:    &newEmail,
	})
	if err != nil || updated.Nickname != "alice_new" {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}

	mock.ExpectQuery(queryPattern(readProfileByIDQuery)).
		WithArgs(int64(1)).
		WillReturnRows(profileRows(1, "alice_new"))
	if _, err := repository.Update(ctx, 1, UpdateProfileParams{}); err != nil {
		t.Fatalf("Update(empty) error = %v", err)
	}

	mock.ExpectExec(queryPattern(deleteProfileQuery)).
		WithArgs(int64(1)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.Delete(ctx, 1); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	mock.ExpectExec(queryPattern(deleteProfileQuery)).
		WithArgs(int64(2)).
		WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.Delete(ctx, 2); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Delete(missing) error = %v", err)
	}
}

func TestProfileRepositoryErrors(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewProfileRepository(mock)

	mock.ExpectQuery(queryPattern(readProfileByIDQuery)).
		WithArgs(int64(1)).
		WillReturnError(pgx.ErrNoRows)
	if _, err := repository.ReadByID(ctx, 1); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("ReadByID(missing) error = %v", err)
	}

	uniqueError := &pgconn.PgError{Code: "23505"}
	mock.ExpectQuery(queryPattern(createProfileQuery)).
		WithArgs("alice", nil, "hash").
		WillReturnError(uniqueError)
	if _, err := repository.Create(ctx, CreateProfileParams{Nickname: "alice", PasswordHash: "hash"}); !errors.Is(err, ErrProfileConflict) {
		t.Fatalf("Create(conflict) error = %v", err)
	}
}

func TestProfileRepositoryListsAndCompleteUpdate(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewProfileRepository(mock)

	if profiles, err := repository.ReadProfilesByIDs(ctx, nil); err != nil || len(profiles) != 0 {
		t.Fatalf("ReadProfilesByIDs(empty) = %v, %v", profiles, err)
	}
	mock.ExpectQuery(queryPattern(readProfilesByIDsQuery)).WithArgs([]int64{1, 2}).WillReturnRows(profileRowsWithAvatar(1, "alice", "/api/media/alice.png"))
	profiles, err := repository.ReadProfilesByIDs(ctx, []int64{1, 2})
	if err != nil || len(profiles) != 1 || len(profiles[0].AvatarURLs) != 1 {
		t.Fatalf("ReadProfilesByIDs() = %+v, %v", profiles, err)
	}
	mock.ExpectQuery(queryPattern(readProfilesByUIDsQuery)).WithArgs(pgxmock.AnyArg()).WillReturnRows(profileRowsWithAvatar(1, "alice", "/api/media/alice.png"))
	profiles, err = repository.ReadProfilesByUIDs(ctx, []string{"550e8400-e29b-41d4-a716-446655440000"})
	if err != nil || len(profiles) != 1 || profiles[0].Nickname != "alice" {
		t.Fatalf("ReadProfilesByUIDs() = %+v, %v", profiles, err)
	}
	if _, err := repository.ReadProfilesByUIDs(ctx, []string{"bad-uuid"}); err == nil {
		t.Fatal("ReadProfilesByUIDs(invalid) error = nil")
	}

	mock.ExpectQuery(queryPattern(listProfilesForSearchQuery)).WithArgs(2, 0).WillReturnRows(profileRowsWithAvatar(1, "alice", "/api/media/alice.png"))
	profiles, err = repository.ListForSearch(ctx, 0, 2)
	if err != nil || len(profiles) != 1 || profiles[0].Nickname != "alice" {
		t.Fatalf("ListForSearch() = %+v, %v", profiles, err)
	}
	mock.ExpectQuery(queryPattern(listPopularProfilesQuery)).WithArgs("", 2).WillReturnRows(profileRowsWithAvatar(1, "alice", "/api/media/alice.png"))
	profiles, nextCursor, hasMore, err := repository.ListPopular(ctx, "", 1)
	if err != nil || nextCursor != "" || hasMore || len(profiles) != 1 || profiles[0].Nickname != "alice" {
		t.Fatalf("ListPopular() = %+v, %q, %t, %v", profiles, nextCursor, hasMore, err)
	}
	if _, err := repository.ListForSearch(ctx, -1, 1); err == nil {
		t.Fatal("ListForSearch(invalid) error = nil")
	}

	nickname, phone, city, education, workplace := " alice ", " +7999 ", " Moscow ", " University ", " Company "
	gender := domain.Gender("female")
	birthday := time.Date(2000, 2, 3, 0, 0, 0, 0, time.UTC)
	updateQuery := fmt.Sprintf(updateProfileQuery, "nickname = $1, phone_number = $2, gender = $3, birthday = $4, city = $5, education = $6, workplace = $7, updated_at = NOW()", 8)
	mock.ExpectQuery(queryPattern(updateQuery)).WithArgs("alice", "+7999", "female", birthday, "Moscow", "University", "Company", int64(1)).WillReturnRows(profileRows(1, "alice"))
	updated, err := repository.Update(ctx, 1, UpdateProfileParams{Nickname: &nickname, PhoneNumber: &phone, Gender: &gender, Birthday: &birthday, City: &city, Education: &education, Workplace: &workplace})
	if err != nil || updated.Nickname != "alice" {
		t.Fatalf("Update(full) = %+v, %v", updated, err)
	}
}

func stringPointer(value string) *string { return &value }
