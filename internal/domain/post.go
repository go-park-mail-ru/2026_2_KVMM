package domain

import (
	"time"
)

type PostAuthorType string

const (
	AuthorProfile   PostAuthorType = "profile"
	AuthorCommunity PostAuthorType = "community"
)

// Post — публикация пользователя в ленте
//
//easyjson:json
type Post struct {
	ID                 int64        `json:"-"`
	UID                string       `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	PostText           *string      `json:"post_text,omitempty" example:"Привет, мир!"`
	AuthorProfileID    *int64       `json:"-"`
	AuthorProfileUID   *string      `json:"author_profile_uid,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	AuthorCommunityID  *int64       `json:"-"`
	AuthorCommunityUID *string      `json:"author_community_uid,omitempty"`
	RepostFrom         *int64       `json:"-"`
	RepostFromUID      *string      `json:"repost_from,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Author             Author       `json:"author"`
	CreatedAt          time.Time    `json:"created_at" example:"2026-01-01T12:00:00Z"`
	UpdatedAt          *time.Time   `json:"updated_at,omitempty"`
	DeletedAt          *time.Time   `json:"deleted_at,omitempty"`
	CommentsCount      int64        `json:"comments_count" example:"0"`
	RepostsCount       int64        `json:"reposts_count" example:"0"`
	IsRepostedByMe     bool         `json:"is_reposted_by_me" example:"false"`
	LikesCount         int64        `json:"likes_count" example:"0"`
	IsLikedByMe        bool         `json:"is_liked_by_me" example:"false"`
	MediaCount         int64        `json:"media_count" example:"1"`
	Attachments        []Attachment `json:"attachments,omitempty"`
	MediaURLs          []string     `json:"media_urls,omitempty"`
}

// PostLikersResponse содержит страницу друзей, поставивших лайк публикации.
//
//easyjson:json
type PostLikersResponse struct {
	PostUID    string         `json:"post_uid"`
	Profiles   []ShortProfile `json:"profiles"`
	Cursor     string         `json:"cursor,omitempty"`
	Limit      int            `json:"limit"`
	HasMore    bool           `json:"has_more"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// Post — публикация пользователя в ленте
//
//easyjson:json
type PostUpdateRequest struct {
	ID        int64    `json:"-"`
	UID       string   `json:"uid,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	PostText  *string  `json:"post_text,omitempty" example:"Привет, мир!"`
	MediaURLs []string `json:"media_urls,omitempty"`
}

//easyjson:json
type Author struct {
	// Name - для пользователей: surname + " " + profileName, если не добавлено Name - nickname;
	// Name - для сообществ: community_name
	Name      string         `json:"name" example:"Petrov Ivan"`
	AvatarURL string         `json:"avatar_urls,omitempty" example:"/api/media/avatar1.png"`
	Type      PostAuthorType `json:"type,omitempty" example:"profile"`
}

// CreatePostRequest содержит данные для создания публикации
//
//easyjson:json
type CreatePostRequest struct {
	AttachmentUIDs []string `json:"attachment_uids,omitempty"`
	PostText       string   `json:"post_text,omitempty" example:"Привет, мир!"`
	MediaURLs      []string `json:"media_urls,omitempty"`
}

// RepostPostRequest содержит UUID исходной публикации для репоста.
//
//easyjson:json
type RepostPostRequest struct {
	RepostFromUID string `json:"repost_from" example:"550e8400-e29b-41d4-a716-446655440000" validate:"required"`
}

// RepostPostResponse возвращает созданный репост и его исходную публикацию.
//
//easyjson:json
type RepostPostResponse struct {
	Post    Post   `json:"post"`
	Parents []Post `json:"parents"`
}

// RemoveRepostResponse сообщает UUID удалённой публикации-репоста.
//
//easyjson:json
type RemoveRepostResponse struct {
	RepostUID string `json:"repost_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
}

// UpdatePostRequest новый текст публикации.
//
//easyjson:json
type UpdatePostRequest struct {
	AttachmentUIDs []string `json:"attachment_uids,omitempty"`
	PostID         int64    `json:"-"`
	PostUID        string   `json:"post_uid" example:"550e8400-e29b-41d4-a716-446655440000" validate:"required"`
	PostText       *string  `json:"post_text" example:"Обновлённый текст" validate:"required"`
}

// UserPostsResponse страница публикаций конкретного пользователя
//
//easyjson:json
type UserPostsResponse struct {
	Posts         []Post `json:"posts"`
	Parents       []Post `json:"parents"`
	ProfileID     int64  `json:"-"`
	ProfileUID    string `json:"profile_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Cursor        int64  `json:"-"`
	CursorUID     string `json:"cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Limit         int    `json:"limit" example:"10"`
	HasMore       bool   `json:"has_more" example:"true"`
	NextCursor    int64  `json:"-"`
	NextCursorUID string `json:"next_cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
}
