package sticker

import (
	"context"
	"errors"
	"kvmm/internal/domain"
)

var ErrUnavailable = errors.New("stickers unavailable")

type adminAccess interface {
	CheckAccess(context.Context, string) error
}
type adminWriter interface {
	AuthorizeStickerWrite(context.Context, string, string) error
}
type adminCatalog interface {
	Packs(context.Context, int64, bool, bool) ([]domain.StickerPack, error)
	SetPublished(context.Context, string, bool) error
}
type adminCreator interface {
	Create(context.Context, string, [][]byte, int) (domain.StickerPack, error)
}
type Administration struct {
	access  adminAccess
	creator adminCreator
	catalog adminCatalog
}

func NewAdministration(access adminAccess, creator adminCreator, catalog adminCatalog) *Administration {
	return &Administration{access: access, creator: creator, catalog: catalog}
}
func (a *Administration) authorizeWrite(ctx context.Context, token, csrf string) error {
	writer, ok := a.access.(adminWriter)
	if !ok {
		return ErrUnavailable
	}
	return writer.AuthorizeStickerWrite(ctx, token, csrf)
}
func (a *Administration) List(ctx context.Context, token string) ([]domain.StickerPack, error) {
	if err := a.access.CheckAccess(ctx, token); err != nil {
		return nil, err
	}
	if a.catalog == nil {
		return nil, ErrUnavailable
	}
	return a.catalog.Packs(ctx, 0, true, false)
}

// Create проверяет права до чтения файлов из запроса.
func (a *Administration) Create(ctx context.Context, token, csrf string, read func() (string, [][]byte, int, error)) (domain.StickerPack, error) {
	if err := a.authorizeWrite(ctx, token, csrf); err != nil {
		return domain.StickerPack{}, err
	}
	if a.creator == nil {
		return domain.StickerPack{}, ErrUnavailable
	}
	name, files, cover, err := read()
	if err != nil {
		return domain.StickerPack{}, err
	}
	return a.creator.Create(ctx, name, files, cover)
}

// SetPublished проверяет права и идентификатор до чтения параметров запроса.
func (a *Administration) SetPublished(ctx context.Context, token, csrf, uid string, read func() (bool, error)) error {
	if err := a.authorizeWrite(ctx, token, csrf); err != nil {
		return err
	}
	if !domain.IsUUID(uid) {
		return ErrInvalidUID
	}
	published, err := read()
	if err != nil {
		return err
	}
	if a.catalog == nil {
		return ErrUnavailable
	}
	return a.catalog.SetPublished(ctx, uid, published)
}
