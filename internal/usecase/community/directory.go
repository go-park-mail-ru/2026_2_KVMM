package community

import (
	"context"

	"kvmm/internal/domain"
)

type directoryStore interface {
	CommunityIDByUID(context.Context, string) (int64, error)
	AuthorizePostWrite(context.Context, int64, string) (int64, string, error)
	ReadByIDs(context.Context, []int64) ([]domain.Community, error)
}

// Directory handles community lookups and posting permissions for other services.
type Directory struct{ directoryStore }

func NewDirectory(store directoryStore) *Directory { return &Directory{store} }

func (d *Directory) AuthorizePostWrite(ctx context.Context, profileID int64, uid string) (int64, string, error) {
	if profileID <= 0 {
		return 0, "", domain.ErrCommunityForbidden
	}
	return d.directoryStore.AuthorizePostWrite(ctx, profileID, uid)
}
