package attachment

import (
	"context"
	"errors"
	"io"

	"kvmm/internal/domain"
	sessionusecase "kvmm/internal/usecase/session"
)

var (
	ErrUnauthorized      = sessionusecase.ErrUnauthorized
	ErrInvalidCSRF       = sessionusecase.ErrInvalidCSRF
	ErrInvalidAttachment = domain.ErrInvalidAttachment
	ErrNotFound          = domain.ErrAttachmentNotFound
	ErrInvalidFile       = errors.New("file is required and must be at most 10 MiB")
)

const MaxSize = domain.MaxAttachmentSize

type Content interface {
	io.ReadSeekCloser
	io.ReaderAt
}

type repository interface {
	Create(context.Context, int64, string, io.Reader) (domain.Attachment, error)
	Open(context.Context, string, int64) (Content, domain.Attachment, error)
}
type UseCase struct {
	repo     repository
	sessions *sessionusecase.UseCase
}

func New(repo repository, sessions *sessionusecase.UseCase) *UseCase {
	return &UseCase{repo: repo, sessions: sessions}
}

// Upload проверяет доступ до чтения файла и передаёт его в хранилище.
func (u *UseCase) Upload(ctx context.Context, token, csrf string, open func() (io.ReadCloser, string, error)) (domain.Attachment, error) {
	id, err := u.sessions.Authorize(token, csrf)
	if err != nil {
		return domain.Attachment{}, err
	}
	file, name, err := open()
	if err != nil {
		return domain.Attachment{}, ErrInvalidFile
	}
	defer file.Close()
	return u.repo.Create(ctx, id, name, file)
}

// Download разрешает анонимный доступ только к общедоступным вложениям.
func (u *UseCase) Download(ctx context.Context, token, uid string) (Content, domain.Attachment, error) {
	var viewer int64
	if token != "" {
		viewer, _, _ = u.sessions.Read(token)
	}
	return u.repo.Open(ctx, uid, viewer)
}
