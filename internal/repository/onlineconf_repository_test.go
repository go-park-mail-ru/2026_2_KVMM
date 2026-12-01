package repository

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func onlineConfEntryRows(entries ...[]any) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{
		"id", "uid", "scope", "name", "kind", "value", "rollout",
		"created_by_profile_id", "updated_by_profile_id", "created_at", "updated_at",
	})
	for _, entry := range entries {
		rows.AddRow(entry...)
	}
	return rows
}

func onlineConfEntryRow(id int64, name string, kind domain.OnlineConfEntryKind, value string, rollout any) []any {
	return []any{
		id,
		pgtype.UUID{Bytes: [16]byte{byte(id)}, Valid: true},
		pgtype.Text{String: "posts", Valid: true},
		name,
		pgtype.Text{String: string(kind), Valid: true},
		[]byte(value),
		rollout,
		int64(10),
		int64(11),
		time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
		nil,
	}
}

func onlineConfTargetRows(targets ...[]any) *pgxmock.Rows {
	rows := pgxmock.NewRows([]string{"entry_id", "profile_id", "profile_uid", "mode"})
	for _, target := range targets {
		rows.AddRow(target...)
	}
	return rows
}

func TestOnlineConfRepositoryReadListAndSnapshot(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewOnlineConfRepository(mock)
	uid := "550e8400-e29b-41d4-a716-446655440000"

	mock.ExpectQuery(queryPattern(readOnlineConfEntryQuery)).
		WithArgs(uid).
		WillReturnRows(onlineConfEntryRows(onlineConfEntryRow(1, "likes_enabled", domain.OnlineConfEntryFlag, "null", pgtype.Int2{Int16: 20, Valid: true})))
	mock.ExpectQuery(queryPattern(listOnlineConfTargetsQuery)).
		WithArgs([]int64{1}).
		WillReturnRows(onlineConfTargetRows([]any{int64(1), int64(7), pgtype.UUID{Bytes: [16]byte{7}, Valid: true}, pgtype.Text{String: "include", Valid: true}}))
	entry, err := repository.ReadEntry(ctx, " "+uid+" ")
	if err != nil || entry.Name != "likes_enabled" || len(entry.Include) != 1 || entry.Rollout == nil || *entry.Rollout != 20 {
		t.Fatalf("ReadEntry() = %+v, %v", entry, err)
	}

	mock.ExpectQuery(queryPattern(listOnlineConfEntriesQuery)).
		WithArgs("posts", "likes").
		WillReturnRows(onlineConfEntryRows(
			onlineConfEntryRow(1, "likes_enabled", domain.OnlineConfEntryFlag, "null", pgtype.Int2{Int16: 10, Valid: true}),
			onlineConfEntryRow(2, "max_text_length", domain.OnlineConfEntryConfig, "256", nil),
		))
	mock.ExpectQuery(queryPattern(listOnlineConfTargetsQuery)).
		WithArgs([]int64{1, 2}).
		WillReturnRows(onlineConfTargetRows([]any{int64(1), int64(8), pgtype.UUID{Bytes: [16]byte{8}, Valid: true}, pgtype.Text{String: "exclude", Valid: true}}))
	entries, err := repository.ListEntries(ctx, domain.OnlineConfScopePosts, " likes ")
	if err != nil || len(entries) != 2 || len(entries[0].Exclude) != 1 || string(entries[1].Value) != "256" {
		t.Fatalf("ListEntries() = %+v, %v", entries, err)
	}

	mock.ExpectQuery(queryPattern(listOnlineConfEntriesByScopeQuery)).
		WithArgs("posts").
		WillReturnRows(onlineConfEntryRows(
			onlineConfEntryRow(3, "max_text_length", domain.OnlineConfEntryConfig, "100", nil),
			onlineConfEntryRow(4, "likes_enabled", domain.OnlineConfEntryFlag, "null", pgtype.Int2{Int16: 25, Valid: true}),
		))
	mock.ExpectQuery(queryPattern(listOnlineConfTargetsQuery)).
		WithArgs([]int64{3, 4}).
		WillReturnRows(onlineConfTargetRows(
			[]any{int64(4), int64(7), pgtype.UUID{Bytes: [16]byte{7}, Valid: true}, pgtype.Text{String: "include", Valid: true}},
			[]any{int64(4), int64(8), pgtype.UUID{Bytes: [16]byte{8}, Valid: true}, pgtype.Text{String: "exclude", Valid: true}},
		))
	snapshot, err := repository.Snapshot(ctx, domain.OnlineConfScopePosts)
	if err != nil || string(snapshot.Configs["max_text_length"]) != "100" || snapshot.Flags["likes_enabled"].Rollout != 25 || len(snapshot.Flags["likes_enabled"].IncludeIDs) != 1 || len(snapshot.Flags["likes_enabled"].ExcludeIDs) != 1 {
		t.Fatalf("Snapshot() = %+v, %v", snapshot, err)
	}
}

func TestOnlineConfRepositoryAdminOperationsAndErrors(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewOnlineConfRepository(mock)
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	adminRows := func() *pgxmock.Rows {
		return pgxmock.NewRows([]string{"profile_id", "profile_uid", "created_at"}).
			AddRow(int64(7), pgtype.UUID{Bytes: [16]byte{7}, Valid: true}, createdAt)
	}

	mock.ExpectQuery(queryPattern(createOnlineConfAdminQuery)).
		WithArgs(int64(7), "550e8400-e29b-41d4-a716-446655440000", int64(1)).
		WillReturnRows(adminRows())
	admin, err := repository.CreateAdmin(ctx, CreateOnlineConfAdminParams{ProfileID: 7, ProfileUID: " 550e8400-e29b-41d4-a716-446655440000 ", GrantedByProfileID: 1})
	if err != nil || admin.ProfileUID == "" {
		t.Fatalf("CreateAdmin() = %+v, %v", admin, err)
	}

	mock.ExpectQuery(queryPattern(readOnlineConfAdminByProfileIDQuery)).WithArgs(int64(7)).WillReturnRows(adminRows())
	if admin, err = repository.ReadAdminByProfileID(ctx, 7); err != nil || admin.CreatedAt != createdAt {
		t.Fatalf("ReadAdminByProfileID() = %+v, %v", admin, err)
	}
	mock.ExpectQuery(queryPattern(listOnlineConfAdminsQuery)).WillReturnRows(adminRows())
	if admins, err := repository.ListAdmins(ctx); err != nil || len(admins) != 1 {
		t.Fatalf("ListAdmins() = %+v, %v", admins, err)
	}
	mock.ExpectExec(queryPattern(deleteOnlineConfAdminQuery)).WithArgs(int64(7)).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	if err := repository.DeleteAdmin(ctx, 7); err != nil {
		t.Fatalf("DeleteAdmin() error = %v", err)
	}
	mock.ExpectExec(queryPattern(deleteOnlineConfAdminQuery)).WithArgs(int64(8)).WillReturnResult(pgxmock.NewResult("DELETE", 0))
	if err := repository.DeleteAdmin(ctx, 8); !errors.Is(err, ErrOnlineConfAdminNotFound) {
		t.Fatalf("DeleteAdmin(not found) error = %v", err)
	}
	mock.ExpectQuery(queryPattern(readOnlineConfEntryQuery)).WithArgs("missing").WillReturnError(pgx.ErrNoRows)
	if _, err := repository.ReadEntry(ctx, "missing"); !errors.Is(err, ErrOnlineConfEntryNotFound) {
		t.Fatalf("ReadEntry(not found) error = %v", err)
	}
}

func TestOnlineConfRepositoryHelpers(t *testing.T) {
	value := json.RawMessage(`{"value":1}`)
	if got := onlineConfJSONArgument(value); got != `{"value":1}` {
		t.Fatalf("onlineConfJSONArgument() = %#v", got)
	}
	if got := onlineConfJSONPointerArgument(nil); got != nil {
		t.Fatalf("onlineConfJSONPointerArgument(nil) = %#v", got)
	}
	rollout := 15
	if got := onlineConfIntArgument(&rollout); got != 15 {
		t.Fatalf("onlineConfIntArgument() = %#v", got)
	}
}

func TestOnlineConfRepositoryCreateUpdateAndReadByScopeName(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewOnlineConfRepository(mock)
	rollout := 20
	target := domain.OnlineConfFlagTarget{ProfileID: 7, ProfileUID: "550e8400-e29b-41d4-a716-446655440000", Mode: domain.OnlineConfTargetInclude}

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(createOnlineConfEntryQuery)).WithArgs("posts", "likes_enabled", "flag", nil, rollout, int64(1)).WillReturnRows(
		onlineConfEntryRows(onlineConfEntryRow(1, "likes_enabled", domain.OnlineConfEntryFlag, "null", pgtype.Int2{Int16: 20, Valid: true})),
	)
	mock.ExpectExec(queryPattern(insertOnlineConfTargetsQuery)).WithArgs(int64(1), []int64{7}, []string{target.ProfileUID}, []string{"include"}).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectCommit()
	created, err := repository.CreateEntry(ctx, CreateOnlineConfEntryParams{Scope: domain.OnlineConfScopePosts, Name: " likes_enabled ", Kind: domain.OnlineConfEntryFlag, Rollout: &rollout, Targets: []domain.OnlineConfFlagTarget{target}, CreatedByProfileID: 1})
	if err != nil || created.Rollout == nil || *created.Rollout != rollout || len(created.Include) != 1 {
		t.Fatalf("CreateEntry() = %+v, %v", created, err)
	}

	updatedRollout := 40
	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(updateOnlineConfEntryQuery)).WithArgs("550e8400-e29b-41d4-a716-446655440000", nil, updatedRollout, int64(2)).WillReturnRows(
		onlineConfEntryRows(onlineConfEntryRow(1, "likes_enabled", domain.OnlineConfEntryFlag, "null", pgtype.Int2{Int16: 40, Valid: true})),
	)
	mock.ExpectExec(queryPattern(deleteOnlineConfTargetsQuery)).WithArgs(int64(1)).WillReturnResult(pgxmock.NewResult("DELETE", 1))
	mock.ExpectExec(queryPattern(insertOnlineConfTargetsQuery)).WithArgs(int64(1), []int64{7}, []string{target.ProfileUID}, []string{"include"}).WillReturnResult(pgxmock.NewResult("INSERT", 1))
	mock.ExpectQuery(queryPattern(listOnlineConfTargetsQuery)).WithArgs([]int64{1}).WillReturnRows(onlineConfTargetRows([]any{int64(1), int64(7), pgtype.UUID{Bytes: [16]byte{7}, Valid: true}, pgtype.Text{String: "include", Valid: true}}))
	mock.ExpectCommit()
	updated, err := repository.UpdateEntry(ctx, " 550e8400-e29b-41d4-a716-446655440000 ", UpdateOnlineConfEntryParams{Rollout: &updatedRollout, ReplaceTargets: true, Targets: []domain.OnlineConfFlagTarget{target}, UpdatedByProfileID: 2})
	if err != nil || updated.Rollout == nil || *updated.Rollout != updatedRollout || len(updated.Include) != 1 {
		t.Fatalf("UpdateEntry() = %+v, %v", updated, err)
	}

	mock.ExpectQuery(queryPattern(readOnlineConfEntryByScopeNameQuery)).WithArgs("posts", "likes_enabled").WillReturnRows(
		onlineConfEntryRows(onlineConfEntryRow(1, "likes_enabled", domain.OnlineConfEntryFlag, "null", pgtype.Int2{Int16: 40, Valid: true})),
	)
	mock.ExpectQuery(queryPattern(listOnlineConfTargetsQuery)).WithArgs([]int64{1}).WillReturnRows(onlineConfTargetRows())
	if entry, err := repository.ReadEntryByScopeName(ctx, domain.OnlineConfScopePosts, " likes_enabled "); err != nil || entry.Name != "likes_enabled" {
		t.Fatalf("ReadEntryByScopeName() = %+v, %v", entry, err)
	}
}
