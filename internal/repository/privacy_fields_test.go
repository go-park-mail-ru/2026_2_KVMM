package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestVisibleInterestsAndSubscriptions(t *testing.T) {
	const uid = "550e8400-e29b-41d4-a716-446655440000"
	ctx := context.Background()
	pool := newMockPool(t)
	policyRows := func(owner, friend, blocked bool, visibility map[string]string) *pgxmock.Rows {
		return pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility", "allowed"}).AddRow(uid, owner, friend, blocked, false, "name", nil, visibility, true)
	}
	pool.ExpectQuery(queryPattern(listInterestsProfileQuery)).WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(7)))
	pool.ExpectQuery(queryPattern(listInterestsQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"uid", "name", "created_at"}).AddRow(pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, "private", time.Now()))
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(8), []string{uid}).WillReturnRows(policyRows(false, false, false, map[string]string{"interests": "self"}))
	interests, err := NewInterestRepository(pool).ListVisible(ctx, uid, 8, "")
	if err != nil || len(interests.Interests) != 0 {
		t.Fatalf("interests=%+v err=%v", interests, err)
	}
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(7), []string{uid}).WillReturnRows(policyRows(true, false, false, map[string]string{"communities": "friends"}))
	page, err := NewCommunityRepository(pool).ListVisibleSubscriptions(ctx, uid, 7, 7, "public", "", 10)
	if err != nil || len(page.Communities) != 0 || page.HasMore {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(8), []string{uid}).WillReturnError(errors.New("unavailable"))
	if _, err := NewCommunityRepository(pool).ListVisibleSubscriptions(ctx, uid, 7, 8, "", "", 10); err == nil {
		t.Fatal("privacy error ignored")
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
