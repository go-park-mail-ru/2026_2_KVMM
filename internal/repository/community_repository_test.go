package repository

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func communityRows(rows ...[]any) *pgxmock.Rows {
	result := pgxmock.NewRows([]string{"id", "uid", "community_name", "bio", "created_at", "updated_at", "count", "avatar_url"})
	for _, row := range rows {
		result.AddRow(row...)
	}
	return result
}

func communityRow(id int64, name string) []any {
	return []any{id, pgtype.UUID{Bytes: [16]byte{byte(id)}, Valid: true}, pgtype.Text{String: name, Valid: true}, pgtype.Text{String: "bio", Valid: true}, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), nil, int64(2), nil}
}

func TestCommunityRepositoryCoreOperations(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewCommunityRepository(mock)
	uid := "550e8400-e29b-41d4-a716-446655440000"

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(createCommunityQuery)).WithArgs("Go", "bio").WillReturnRows(communityRows(communityRow(3, "Go")))
	mock.ExpectExec(queryPattern(createCommunityOwnerQuery)).WithArgs(int64(7), int64(3)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	community, err := repository.Create(ctx, 7, domain.CreateCommunityRequest{Name: " Go ", Bio: " bio "})
	if err != nil || community.Name != "Go" || community.SubscribersCount != 1 {
		t.Fatalf("Create() = %+v, %v", community, err)
	}

	mock.ExpectQuery(queryPattern(readCommunityByUIDQuery)).WithArgs(uid).WillReturnRows(communityRows(communityRow(3, "Go")))
	if community, err = repository.Read(ctx, uid); err != nil || community.Name != "Go" {
		t.Fatalf("Read() = %+v, %v", community, err)
	}
	mock.ExpectQuery(queryPattern(communityMembershipRoleQuery)).WithArgs(uid, int64(7)).WillReturnRows(pgxmock.NewRows([]string{"role"}).AddRow("owner"))
	if role, err := repository.MembershipRole(ctx, uid, 7); err != nil || role != "owner" {
		t.Fatalf("MembershipRole() = %q, %v", role, err)
	}

	mock.ExpectQuery(queryPattern(listCommunitiesQuery)).WithArgs("", 2).WillReturnRows(communityRows(communityRow(1, "One"), communityRow(2, "Two")))
	page, err := repository.List(ctx, "", 1)
	if err != nil || !page.HasMore || len(page.Communities) != 1 {
		t.Fatalf("List() = %+v, %v", page, err)
	}
	mock.ExpectQuery(queryPattern(listPopularCommunitiesQuery)).WithArgs("", 2).WillReturnRows(communityRows(communityRow(1, "One"), communityRow(2, "Two")))
	page, err = repository.ListPopular(ctx, "", 1)
	if err != nil || !page.HasMore {
		t.Fatalf("ListPopular() = %+v, %v", page, err)
	}
	mock.ExpectQuery(queryPattern(listCommunitySubscriberIDsQuery)).WithArgs(int64(3), "", 2).WillReturnRows(pgxmock.NewRows([]string{"profile_id", "uid"}).AddRow(int64(7), "660e8400-e29b-41d4-a716-446655440000").AddRow(int64(8), "770e8400-e29b-41d4-a716-446655440000"))
	ids, nextCursor, more, err := repository.ListSubscriberIDs(ctx, 3, "", 1)
	if err != nil || !more || nextCursor != "660e8400-e29b-41d4-a716-446655440000" || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("ListSubscriberIDs() = %v, %q, %t, %v", ids, nextCursor, more, err)
	}
}

func TestCommunityRepositoryMembershipAndErrors(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewCommunityRepository(mock)
	uid := "550e8400-e29b-41d4-a716-446655440000"

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(lockCommunityByUIDQuery)).WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectExec(queryPattern(upsertCommunityMemberQuery)).WithArgs(int64(7), int64(3)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	if err := repository.Subscribe(ctx, 7, uid); err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	mock.ExpectExec(queryPattern(unsubscribeCommunityQuery)).WithArgs(int64(7), uid).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.Unsubscribe(ctx, 7, uid); err != nil {
		t.Fatalf("Unsubscribe() error = %v", err)
	}
	mock.ExpectExec(queryPattern(assignCommunityAdminQuery)).WithArgs(uid, "660e8400-e29b-41d4-a716-446655440000", int64(7), true).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.AssignAdmin(ctx, 7, "660e8400-e29b-41d4-a716-446655440000", uid, true); err != nil {
		t.Fatalf("AssignAdmin() error = %v", err)
	}
	mock.ExpectExec(queryPattern(assignCommunityAdminQuery)).WithArgs(uid, "660e8400-e29b-41d4-a716-446655440000", int64(7), false).WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.AssignAdmin(ctx, 7, "660e8400-e29b-41d4-a716-446655440000", uid, false); !errors.Is(err, ErrCommunityForbidden) {
		t.Fatalf("AssignAdmin(forbidden) error = %v", err)
	}
	mock.ExpectQuery(queryPattern(readCommunityIDByUIDQuery)).WithArgs("missing").WillReturnError(pgx.ErrNoRows)
	if _, err := repository.CommunityIDByUID(ctx, "missing"); !errors.Is(err, ErrCommunityNotFound) {
		t.Fatalf("CommunityIDByUID(missing) = %v", err)
	}
	if _, err := repository.ListForSearch(ctx, -1, 10); err == nil {
		t.Fatal("ListForSearch(invalid) error = nil")
	}
}

func TestCommunityRepositoryPagesAndPermissions(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewCommunityRepository(mock)
	uid := "550e8400-e29b-41d4-a716-446655440000"

	if communities, err := repository.ReadByIDs(ctx, nil); err != nil || len(communities) != 0 {
		t.Fatalf("ReadByIDs(empty) = %v, %v", communities, err)
	}
	mock.ExpectQuery(queryPattern(readCommunitiesByIDsQuery)).WithArgs([]int64{3, 4}).WillReturnRows(communityRows(communityRow(3, "Go")))
	if communities, err := repository.ReadByIDs(ctx, []int64{3, 4}); err != nil || len(communities) != 1 {
		t.Fatalf("ReadByIDs() = %v, %v", communities, err)
	}

	mock.ExpectQuery(queryPattern(listCommunitiesForSearchQuery)).WithArgs(2, 0).WillReturnRows(communityRows(communityRow(3, "Go")))
	if communities, err := repository.ListForSearch(ctx, 0, 2); err != nil || len(communities) != 1 {
		t.Fatalf("ListForSearch() = %v, %v", communities, err)
	}
	mock.ExpectQuery(queryPattern(listCommunitySubscriptionsQuery)).WithArgs(int64(7), "", 2).WillReturnRows(communityRows(communityRow(3, "Go"), communityRow(4, "Rust")))
	page, err := repository.ListSubscriptions(ctx, 7, "", 1)
	if err != nil || !page.HasMore || len(page.Communities) != 1 {
		t.Fatalf("ListSubscriptions() = %+v, %v", page, err)
	}

	name, bio := " New Go ", " new bio "
	mock.ExpectQuery(queryPattern(updateCommunityQuery)).WithArgs(uid, int64(7), "New Go", "new bio").WillReturnRows(communityRows(communityRow(3, "New Go")))
	community, err := repository.Update(ctx, 7, uid, domain.UpdateCommunityRequest{Name: &name, Bio: &bio})
	if err != nil || community.Name != "New Go" {
		t.Fatalf("Update() = %+v, %v", community, err)
	}

	mock.ExpectQuery(queryPattern(listCommunityMembersQuery)).WithArgs(uid, int64(7), "go", "", 2).WillReturnRows(
		pgxmock.NewRows([]string{"uid", "nickname", "profile_name", "surname", "patronymic", "role"}).
			AddRow("660e8400-e29b-41d4-a716-446655440000", "gopher", stringPointer("Go"), stringPointer("Dev"), nil, "member").
			AddRow("770e8400-e29b-41d4-a716-446655440000", "gopher2", stringPointer("Go"), stringPointer("Dev"), nil, "admin"),
	)
	members, err := repository.ListMembers(ctx, uid, 7, "go", "", 1)
	if err != nil || !members.HasMore || len(members.Members) != 1 || members.Members[0].Role != "member" {
		t.Fatalf("ListMembers() = %+v, %v", members, err)
	}
	mock.ExpectQuery(queryPattern(listCommunityAdminsQuery)).WithArgs(uid, "", 2).WillReturnRows(
		pgxmock.NewRows([]string{"uid", "nickname", "profile_name", "surname", "patronymic", "role"}).
			AddRow("770e8400-e29b-41d4-a716-446655440000", "gopher2", stringPointer("Go"), stringPointer("Dev"), nil, "admin").
			AddRow("880e8400-e29b-41d4-a716-446655440000", "gopher3", stringPointer("Go"), stringPointer("Dev"), nil, "admin"),
	)
	admins, err := repository.ListAdmins(ctx, uid, "", 1)
	if err != nil || !admins.HasMore || len(admins.Admins) != 1 {
		t.Fatalf("ListAdmins() = %+v, %v", admins, err)
	}

	mock.ExpectQuery(queryPattern(authorizeCommunityPostWriteQuery)).WithArgs(uid, int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id", "community_name"}).AddRow(int64(3), "Go"))
	communityID, communityName, err := repository.AuthorizePostWrite(ctx, 7, uid)
	if err != nil || communityID != 3 || communityName != "Go" {
		t.Fatalf("AuthorizePostWrite() = %d, %q, %v", communityID, communityName, err)
	}
	mock.ExpectQuery(queryPattern(authorizeCommunityPostWriteQuery)).WithArgs(uid, int64(8)).WillReturnError(pgx.ErrNoRows)
	if _, _, err := repository.AuthorizePostWrite(ctx, 8, uid); !errors.Is(err, ErrCommunityForbidden) {
		t.Fatalf("AuthorizePostWrite(forbidden) error = %v", err)
	}
}

func TestCommunityRepositoryDeleteAndAvatar(t *testing.T) {
	ctx := context.Background()
	mediaDir := t.TempDir()
	mock := newMockPool(t)
	repository := NewCommunityRepository(mock, mediaDir, "/api/media/")
	uid := "550e8400-e29b-41d4-a716-446655440000"

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(deleteCommunityQuery)).WithArgs(uid, int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectExec(queryPattern(deleteCommunityMembersQuery)).WithArgs(int64(3)).WillReturnResult(pgxmock.NewResult("UPDATE", 2))
	mock.ExpectExec(queryPattern(deleteCommunityPostsQuery)).WithArgs(int64(3)).WillReturnResult(pgxmock.NewResult("UPDATE", 5))
	mock.ExpectCommit()
	if err := repository.Delete(ctx, 7, uid); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(deleteCommunityQuery)).WithArgs(uid, int64(8)).WillReturnError(pgx.ErrNoRows)
	mock.ExpectQuery(queryPattern(communityExistsByUIDQuery)).WithArgs(uid).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	if err := repository.Delete(ctx, 8, uid); !errors.Is(err, ErrCommunityForbidden) {
		t.Fatalf("Delete(forbidden) error = %v", err)
	}

	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	avatarUID := pgtype.UUID{Bytes: [16]byte{9}, Valid: true}
	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(createCommunityAvatarAuthorizationQuery)).WithArgs(uid, int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectQuery(queryPattern(createMediaQuery)).WithArgs(gomockAnyString{}).WillReturnRows(pgxmock.NewRows([]string{"id", "uid", "created_at"}).AddRow(int64(9), avatarUID, createdAt))
	mock.ExpectExec(queryPattern(createCommunityAvatarQuery)).WithArgs(int64(3), int64(9)).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	avatar, err := repository.CreateAvatar(ctx, 7, uid, domain.UploadAvatarRequest{Data: testPNG})
	if err != nil || avatar.ID != 9 || !strings.HasPrefix(avatar.URL, "/api/media/community_avatars/") {
		t.Fatalf("CreateAvatar() = %+v, %v", avatar, err)
	}
	if _, err := os.Stat(filepath.Join(mediaDir, strings.TrimPrefix(avatar.URL, "/api/media/"))); err != nil {
		t.Fatalf("CreateAvatar() did not save file: %v", err)
	}
}
