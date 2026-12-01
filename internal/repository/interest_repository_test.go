package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	"kvmm/internal/domain"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pashagolub/pgxmock/v4"
)

func TestInterestRepositoryCreateListAndDelete(t *testing.T) {
	ctx := context.Background()
	mock := newMockPool(t)
	repository := NewInterestRepository(mock)
	createdAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	mock.ExpectBegin()
	mock.ExpectExec(queryPattern(interestLockQuery)).WithArgs("profile-interest:7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(queryPattern(interestProfileExistsQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(queryPattern(interestCountQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(queryPattern(createInterestQuery)).WithArgs(int64(7), "Go").WillReturnRows(
		pgxmock.NewRows([]string{"uid", "interest_name", "created_at"}).AddRow(pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, "Go", createdAt),
	)
	mock.ExpectCommit()
	interest, err := repository.Create(ctx, 7, " Go ")
	if err != nil || interest.Name != "Go" || interest.UID == "" {
		t.Fatalf("Create() = %+v, %v", interest, err)
	}

	profileUID := "550e8400-e29b-41d4-a716-446655440000"
	mock.ExpectQuery(queryPattern(listInterestsProfileQuery)).WithArgs(profileUID).WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int64(7)))
	mock.ExpectQuery(queryPattern(listInterestsQuery)).WithArgs(int64(7)).WillReturnRows(
		pgxmock.NewRows([]string{"uid", "interest_name", "created_at"}).
			AddRow(pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, "Go", createdAt).
			AddRow(pgtype.UUID{Bytes: [16]byte{2}, Valid: true}, "Music", createdAt),
	)
	response, err := repository.List(ctx, profileUID)
	if err != nil || len(response.Interests) != 2 || response.Interests[1].Name != "Music" {
		t.Fatalf("List() = %+v, %v", response, err)
	}

	mock.ExpectExec(queryPattern(deleteInterestQuery)).WithArgs(int64(7), profileUID).WillReturnResult(pgxmock.NewResult("UPDATE", 1))
	if err := repository.Delete(ctx, 7, " "+profileUID+" "); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	mock.ExpectExec(queryPattern(deleteInterestQuery)).WithArgs(int64(7), "missing").WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.Delete(ctx, 7, "missing"); !errors.Is(err, ErrInterestNotFound) {
		t.Fatalf("Delete(not found) error = %v", err)
	}
}

func TestInterestRepositoryValidationAndLimits(t *testing.T) {
	ctx := context.Background()
	if _, err := NewInterestRepository(newMockPool(t)).Create(ctx, 0, "Go"); !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("Create(invalid profile) error = %v", err)
	}

	mock := newMockPool(t)
	repository := NewInterestRepository(mock)
	mock.ExpectBegin()
	mock.ExpectExec(queryPattern(interestLockQuery)).WithArgs("profile-interest:7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectQuery(queryPattern(interestProfileExistsQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"exists"}).AddRow(true))
	mock.ExpectQuery(queryPattern(interestCountQuery)).WithArgs(int64(7)).WillReturnRows(pgxmock.NewRows([]string{"count"}).AddRow(domain.MaxProfileInterests))
	if _, err := repository.Create(ctx, 7, "Go"); !errors.Is(err, ErrInterestLimit) {
		t.Fatalf("Create(limit) error = %v", err)
	}
	mock.ExpectExec(queryPattern(deleteInterestQuery)).WithArgs(int64(0), "").WillReturnResult(pgxmock.NewResult("UPDATE", 0))
	if err := repository.Delete(ctx, 0, ""); !errors.Is(err, ErrInterestNotFound) {
		t.Fatalf("Delete(invalid) error = %v", err)
	}
}
