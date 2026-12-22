package domain

import (
	"encoding/json"
	"time"
)

type CreatePostParams struct {
	AttachmentUIDs    []string
	AttachmentOwnerID int64
	PostText          *string
	AuthorProfileID   *int64
	AuthorCommunityID *int64
}

type UpdatePostParams struct {
	AttachmentUIDs    []string
	AttachmentOwnerID int64
	PostText          *string
}

type CreateSuggestedCommunityPostParams struct {
	AttachmentUIDs []string

	PostText             *string
	AuthorProfileID      int64
	SuggestedCommunityID int64
}

type CreateProfileParams struct {
	Nickname string
	Email    *string

	PasswordHash string
}

type UpdateProfileParams struct {
	Nickname    *string
	Email       *string
	PhoneNumber *string
	ProfileName *string
	Surname     *string
	Patronymic  *string
	Gender      *Gender
	Birthday    *time.Time
	Bio         *string
	City        *string
	Education   *string
	Workplace   *string

	PasswordHash *string
}

type AuthProfile struct {
	Profile      Profile
	PasswordHash string `json:"-"`
}

type CreateMessageParams struct {
	ChatID      int64
	AuthorID    int64
	MessageText *string
	RepostFrom  *int64
	ReplyFrom   *int64
}

type CreateMessageByUUIDParams struct {
	StickerUID     string
	AttachmentUIDs []string
	ChatUID        string
	AuthorID       int64
	MessageText    *string
	RepostFromUID  string
	ReplyFromUID   string
}

type CreateOnlineConfEntryParams struct {
	Scope              OnlineConfScope
	Name               string
	Kind               OnlineConfEntryKind
	Value              json.RawMessage
	Rollout            *int
	Targets            []OnlineConfFlagTarget
	CreatedByProfileID int64
}

type UpdateOnlineConfEntryParams struct {
	Value              *json.RawMessage
	Rollout            *int
	ReplaceTargets     bool
	Targets            []OnlineConfFlagTarget
	UpdatedByProfileID int64
}

type CreateOnlineConfAdminParams struct {
	ProfileID          int64
	ProfileUID         string
	GrantedByProfileID int64
}
