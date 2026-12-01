package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestCommunityTopicRepositoryCreateListAndDelete(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewCommunityTopicRepository(mock)
	communityUID := "550e8400-e29b-41d4-a716-446655440000"
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(authorizeCommunityTopicQuery)).WithArgs(communityUID, int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectExec(queryPattern(communityTopicLockQuery)).WithArgs("community-topic:3").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(queryPattern(countCommunityTopicsQuery)).WithArgs(int64(3)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(queryPattern(createCommunityTopicQuery)).WithArgs(int64(3), "Go").WillReturnRows(
		pgxmock.NewRows([]string{"uid", "topic_name", "created_at"}).AddRow(pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, "Go", createdAt),
	)
	mock.ExpectCommit()
	topic, err := repository.Create(ctx, 7, communityUID, " Go ")
	if err != nil || topic.Name != "Go" || topic.UID == "" {
		t.Fatalf("Create() = %+v, %v", topic, err)
	}

	mock.ExpectQuery(queryPattern(readCommunityIDByUIDQuery)).WithArgs(communityUID).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectQuery(queryPattern(listCommunityTopicsQuery)).WithArgs(communityUID).WillReturnRows(
		pgxmock.NewRows([]string{"uid", "topic_name", "created_at"}).AddRow(pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, "Go", createdAt),
	)
	response, err := repository.List(ctx, communityUID)
	if err != nil || len(response.Topics) != 1 || response.Topics[0].Name != "Go" {
		t.Fatalf("List() = %+v, %v", response, err)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(authorizeCommunityTopicQuery)).WithArgs(communityUID, int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectExec(queryPattern(deleteCommunityTopicQuery)).WithArgs(int64(3), "topic").WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	mock.ExpectCommit()
	if err := repository.Delete(ctx, 7, communityUID, " topic "); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
}

func TestCommunityTopicRepositoryErrors(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewCommunityTopicRepository(mock)
	mock.ExpectQuery(queryPattern(readCommunityIDByUIDQuery)).WithArgs("missing").WillReturnError(pgx.ErrNoRows)
	if _, err := repository.List(ctx, "missing"); !errors.Is(err, ErrCommunityNotFound) {
		t.Fatalf("List(missing) error = %v", err)
	}

	mock.ExpectBegin()
	mock.ExpectQuery(queryPattern(authorizeCommunityTopicQuery)).WithArgs("community", int64(7)).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(3)))
	mock.ExpectExec(queryPattern(deleteCommunityTopicQuery)).WithArgs(int64(3), "missing").WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.Delete(ctx, 7, "community", "missing"); !errors.Is(err, ErrCommunityTopicNotFound) {
		t.Fatalf("Delete(missing) error = %v", err)
	}
}
