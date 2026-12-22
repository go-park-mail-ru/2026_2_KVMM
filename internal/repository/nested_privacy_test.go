package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"

	"kvmm/internal/domain"
	"kvmm/internal/usecase/socialprivacy"
)

func TestChatParticipantsPrivacy(t *testing.T) {
	pool := newMockPool(t)
	uid := uuidString(pgtype.UUID{Bytes: [16]byte{1}, Valid: true})
	pool.ExpectQuery(queryPattern(readParticipantsBatchQuery)).WithArgs([]int64{7}, int64(1)).WillReturnRows(chatParticipantRows(7, "bob"))
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(1), []string{uid}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility"}).AddRow(uid, false, false, true, true, "bob", nil, map[string]string{}))
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 1})
	profiles, err := NewChatRepository(pool).readParticipantsBatch(ctx, []int64{7}, 1)
	if err != nil || len(profiles[7]) != 1 || profiles[7][0].ProfileName != nil || !profiles[7][0].BlockedByMe {
		t.Fatalf("profiles=%+v err=%v", profiles, err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestNestedProfilesPrivacyFailure(t *testing.T) {
	pool := newMockPool(t)
	uid := "550e8400-e29b-41d4-a716-446655440000"
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(1), []string{uid}).WillReturnError(errors.New("unavailable"))
	_, err := socialprivacy.New(NewSocialPrivacyRepository(pool)).ProjectShortProfiles(context.Background(), domain.PrivacyViewer{ID: 1}, []domain.ShortProfile{{UID: uid}})
	if err == nil {
		t.Fatal("privacy error ignored")
	}
}

func TestCommunityMembersPrivacy(t *testing.T) {
	const communityUID = "660e8400-e29b-41d4-a716-446655440000"
	const userUID = "550e8400-e29b-41d4-a716-446655440000"
	pool := newMockPool(t)
	name := "Hidden"
	pool.ExpectQuery(queryPattern(listCommunityMembersQuery)).WithArgs(communityUID, int64(7), "", "", 11).WillReturnRows(pgxmock.NewRows([]string{"uid", "nickname", "profile_name", "surname", "patronymic", "role"}).AddRow(userUID, "nick", &name, nil, nil, "member"))
	pool.ExpectQuery("SELECT p.uid::text").WithArgs(int64(7), []string{userUID}).WillReturnRows(pgxmock.NewRows([]string{"uid", "owner", "friend", "blocked", "mine", "nickname", "age", "visibility"}).AddRow(userUID, false, false, false, false, "nick", nil, map[string]string{"profile_name": "self"}))
	ctx := domain.WithPrivacyViewer(context.Background(), domain.PrivacyViewer{ID: 7})
	page, err := NewCommunityRepository(pool).ListMembers(ctx, communityUID, 7, "", "", 10)
	if err != nil || len(page.Members) != 1 || page.Members[0].ProfileName != nil {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	if err = pool.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
