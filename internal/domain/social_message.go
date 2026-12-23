package domain

import (
	"errors"
	"time"
)

var ErrSocialMessageNotFound = errors.New("social message not found")

type SocialMessageChange struct {
	ChatID    int64
	ChatUID   string
	ChangedAt time.Time
}
