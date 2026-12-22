package repository

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
)

func TestNormalizeSocialError(t *testing.T) {
	if err := normalizeSocialError(fmt.Errorf("lookup: %w", pgx.ErrNoRows)); !errors.Is(err, domain.ErrSocialNotFound) {
		t.Fatalf("missing record error = %v", err)
	}
	other := errors.New("database unavailable")
	if err := normalizeSocialError(other); !errors.Is(err, other) {
		t.Fatalf("unexpected error = %v", err)
	}
	if err := normalizeSocialError(nil); err != nil {
		t.Fatalf("nil error = %v", err)
	}
}
