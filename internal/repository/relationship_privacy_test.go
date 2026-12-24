package repository

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
	"kvmm/internal/domain"
)

func suggestionRows(id, count int64, visibility map[string]string) *pgxmock.Rows {
	return pgxmock.NewRows([]string{"id", "uid", "nickname", "name", "surname", "patronymic", "avatar", "count", "friend", "visibility", "allowed"}).AddRow(id, pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, "user", "User", "Example", nil, nil, count, false, visibility, true)
}

func TestRelationshipSuggestionsHidePrivateFields(t *testing.T) {
	pool := newMockPool(t)
	pool.ExpectBegin()
	pool.ExpectExec("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ READ ONLY").WillReturnResult(pgxmock.NewResult("SET", 0))
	pool.ExpectQuery(queryPattern(suggestionCandidatesQuery)).WithArgs(int64(1)).WillReturnRows(suggestionRows(3, 2, map[string]string{"friends": "self", "profile_name": "self"}))
	pool.ExpectCommit()
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 1})
	page, err := NewRelationshipRepository(pool).Suggestions(ctx, 1)
	if err != nil || len(page.Profiles) != 1 || page.Profiles[0].CommonCount != nil || page.Profiles[0].Profile.ProfileName != nil {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	data, err := json.Marshal(page)
	if err != nil || strings.Contains(string(data), "common_count") {
		t.Fatalf("JSON=%s err=%v", data, err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRelationshipShortProfileBlocking(t *testing.T) {
	pool := newMockPool(t)
	pool.ExpectQuery(queryPattern(shortProfilesQuery)).WithArgs(pgxmock.AnyArg()).WillReturnRows(shortProfileRows(3))
	uid := uuidString(pgtype.UUID{Bytes: [16]byte{1}, Valid: true})
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(1), []string{uid}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility", "allowed"}).AddRow(uid, false, false, true, true, "user", nil, map[string]string{}, false))
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 1})
	profiles, err := NewRelationshipRepository(pool).loadShortProfiles(ctx, []int64{3})
	profile := profiles[3]
	if err != nil || profile.ProfileName != nil || profile.Surname != nil || !profile.InteractionDisabled || !profile.BlockedByMe {
		t.Fatalf("profile=%+v err=%v", profile, err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
