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

func TestRelationshipSuggestionsHidePrivateFields(t *testing.T) {
	pool := newMockPool(t)
	pool.ExpectQuery(queryPattern(myConnectionsQuery)).WithArgs(int64(1)).WillReturnRows(pgxmock.NewRows([]string{"profile_id"}).AddRow(2))
	pool.ExpectQuery(queryPattern(suggestionCandidatesQuery)).WithArgs(pgxmock.AnyArg()).WillReturnRows(pgxmock.NewRows([]string{"profile_id", "common_count"}).AddRow(3, 2))
	pool.ExpectQuery(queryPattern(shortProfilesQuery)).WithArgs(pgxmock.AnyArg()).WillReturnRows(shortProfileRows(3))
	pool.ExpectQuery(queryPattern(directRelationshipProfilesQuery)).WithArgs(int64(1), pgxmock.AnyArg()).WillReturnRows(pgxmock.NewRows([]string{"profile_id"}))
	uid := uuidString(pgtype.UUID{Bytes: [16]byte{1}, Valid: true})
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(1), []string{uid}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility"}).AddRow(uid, false, false, false, false, "user", nil, map[string]string{"friends": "self", "profile_name": "self"}))
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 1})
	page, err := NewRelationshipRepository(pool).Suggestions(ctx, 1, "", 10)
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
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(1), []string{uid}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility"}).AddRow(uid, false, false, true, true, "user", nil, map[string]string{}))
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
