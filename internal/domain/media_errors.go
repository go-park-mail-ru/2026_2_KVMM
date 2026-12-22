package domain

import "errors"

const MaxAttachmentSize int64 = 10 << 20

var (
	ErrInvalidAttachment      = errors.New("invalid attachment")
	ErrAttachmentNotFound     = errors.New("attachment not found")
	ErrStickerNotFound        = errors.New("sticker pack or sticker not found")
	ErrStickerCommitUncertain = errors.New("sticker pack commit outcome unknown")
)
