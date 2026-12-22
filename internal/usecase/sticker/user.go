package sticker

import (
	"context"
	"errors"
	"kvmm/internal/domain"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrUnauthorized = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF  = sessionusecase.ErrInvalidCSRF
	ErrNotFound     = domain.ErrStickerNotFound
	ErrInvalidUID   = errors.New("invalid pack uid")
)

type catalogRepository interface {
	Packs(context.Context, int64, bool, bool) ([]domain.StickerPack, error)
	Pack(context.Context, int64, string) (domain.StickerPack, error)
	Install(context.Context, int64, string) error
	Uninstall(context.Context, int64, string) error
}
type User struct {
	repo     catalogRepository
	sessions *sessionusecase.UseCase
}

func NewUser(repo catalogRepository, sessions *sessionusecase.UseCase) *User {
	return &User{repo: repo, sessions: sessions}
}
func (u *User) List(ctx context.Context, token string, mine bool) ([]domain.StickerPack, error) {
	id, _, err := u.sessions.Read(token)
	if err != nil {
		return nil, err
	}
	return u.repo.Packs(ctx, id, false, mine)
}
func (u *User) Detail(ctx context.Context, token, uid string) (domain.StickerPack, error) {
	id, _, err := u.sessions.Read(token)
	if err != nil {
		return domain.StickerPack{}, err
	}
	if !domain.IsUUID(uid) {
		return domain.StickerPack{}, ErrInvalidUID
	}
	return u.repo.Pack(ctx, id, uid)
}
func (u *User) Change(ctx context.Context, token, csrf, uid string, install bool) error {
	id, err := u.sessions.Authorize(token, csrf)
	if err != nil {
		return err
	}
	if !domain.IsUUID(uid) {
		return ErrInvalidUID
	}
	if install {
		return u.repo.Install(ctx, id, uid)
	}
	return u.repo.Uninstall(ctx, id, uid)
}
