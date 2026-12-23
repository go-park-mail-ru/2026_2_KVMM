package domain

import "time"

const MaxCommunityTopics = 20

// Community описывает сообщество
//
//easyjson:json
type Community struct {
	ID               int64      `json:"-"`
	UID              string     `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Name             string     `json:"community_name" example:"Go developers"`
	Bio              string     `json:"bio" example:"Сообщество разработчиков Go"`
	AvatarURL        *string    `json:"avatar_url,omitempty" example:"/api/media/community_avatars/avatar.png"`
	SubscribersCount int64      `json:"subscribers_count" example:"42"`
	IsSubscribed     bool       `json:"is_subscribed" example:"true"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        *time.Time `json:"updated_at,omitempty"`
}

// CreateCommunityRequest содержит данные нового сообщества
//
//easyjson:json
type CreateCommunityRequest struct {
	Name string `json:"community_name" validate:"required,min=2,max=128"`
	Bio  string `json:"bio" validate:"max=256"`
}

// CommunityDetails содержит карточку и права текущего пользователя.
//
//easyjson:json
type CommunityDetails struct {
	Community
	// CanEdit разрешает менять карточку, аватар и тематики сообщества. Это право только владельца.
	CanEdit bool `json:"can_edit"`
	// CanModeratePosts разрешает публиковать, редактировать, удалять и модерировать посты сообщества.
	CanModeratePosts bool `json:"can_moderate_posts"`
	// CanDelete разрешает удалить сообщество. Это право только владельца.
	CanDelete bool `json:"can_delete"`
}

//easyjson:json
type CommunityMember struct {
	ShortProfile
	Role string `json:"role"`
}

//easyjson:json
type CommunityMembersPage struct {
	Members    []CommunityMember `json:"members"`
	Cursor     string            `json:"cursor,omitempty"`
	Limit      int               `json:"limit"`
	HasMore    bool              `json:"has_more"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

// CommunityAdminsPage содержит назначенных администраторов сообщества.
// Владелец не включается в этот список: он не является назначенным администратором.
//
//easyjson:json
type CommunityAdminsPage struct {
	Admins     []CommunityMember `json:"admins"`
	Cursor     string            `json:"cursor,omitempty"`
	Limit      int               `json:"limit"`
	HasMore    bool              `json:"has_more"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

// UpdateCommunityRequest содержит изменяемые поля сообщества
//
//easyjson:json
type UpdateCommunityRequest struct {
	Name *string `json:"community_name,omitempty" validate:"omitempty,min=2,max=128"`
	Bio  *string `json:"bio,omitempty" validate:"omitempty,max=256"`
}

// CommunityPage содержит страницу сообществ
//
//easyjson:json
type CommunityPage struct {
	Communities []Community `json:"communities"`
	Cursor      string      `json:"cursor,omitempty"`
	Limit       int         `json:"limit"`
	HasMore     bool        `json:"has_more"`
	NextCursor  string      `json:"next_cursor,omitempty"`
}

// CommunitySubscribersResponse содержит страницу активных участников сообщества.
//
//easyjson:json
type CommunitySubscribersResponse struct {
	Profiles     []ShortProfile `json:"profiles"`
	Cursor       string         `json:"cursor,omitempty"`
	Limit        int            `json:"limit"`
	HasMore      bool           `json:"has_more"`
	NextCursor   string         `json:"next_cursor,omitempty"`
	CommunityUID string         `json:"community_uid"`
}

// CommunityTopic описывает одну тематику сообщества.
//
//easyjson:json
type CommunityTopic struct {
	UID       string    `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Name      string    `json:"name" example:"Программирование"`
	CreatedAt time.Time `json:"created_at"`
}

// CommunityTopicsResponse содержит публичные тематики сообщества.
//
//easyjson:json
type CommunityTopicsResponse struct {
	CommunityUID string           `json:"community_uid"`
	Topics       []CommunityTopic `json:"topics"`
}

// CreateCommunityTopicRequest содержит новую тематику.
//
//easyjson:json
type CreateCommunityTopicRequest struct {
	Name string `json:"name" example:"Программирование"`
}

// AssignCommunityAdminRequest указывает UUID участника, которому назначают администратора
//
//easyjson:json
type AssignCommunityAdminRequest struct {
	ProfileUID string `json:"profile_uid" validate:"required"`
}

// CommunityPostsResponse содержит страницу публикаций сообщества
//
//easyjson:json
type CommunityPostsResponse struct {
	Posts        []Post `json:"posts"`
	Parents      []Post `json:"parents"`
	CommunityUID string `json:"community_uid"`
	Cursor       string `json:"cursor,omitempty"`
	Limit        int    `json:"limit"`
	HasMore      bool   `json:"has_more"`
	NextCursor   string `json:"next_cursor,omitempty"`
}

// CommunityPostRequest содержит данные публикации сообщества
//
//easyjson:json
type CommunityPostRequest struct {
	AttachmentUIDs []string `json:"attachment_uids,omitempty"`
	CommunityUID   string   `json:"community_uid" validate:"required"`
	PostText       *string  `json:"post_text,omitempty"`
}

// SuggestCommunityPostRequest содержит публикацию, предложенную пользователем сообществу.
//
//easyjson:json
type SuggestCommunityPostRequest struct {
	AttachmentUIDs []string `json:"attachment_uids,omitempty"`
	CommunityUID   string   `json:"community_uid" validate:"required"`
	PostText       *string  `json:"post_text,omitempty"`
}

// CommunityPostSuggestionsResponse содержит ожидающие решения публикации сообщества.
//
//easyjson:json
type CommunityPostSuggestionsResponse struct {
	Posts        []Post `json:"posts"`
	CommunityUID string `json:"community_uid"`
	Cursor       string `json:"cursor,omitempty"`
	Limit        int    `json:"limit"`
	HasMore      bool   `json:"has_more"`
	NextCursor   string `json:"next_cursor,omitempty"`
}

// UpdateCommunityPostRequest содержит UUID публикации и её новый текст
//
//easyjson:json
type UpdateCommunityPostRequest struct {
	AttachmentUIDs []string `json:"attachment_uids,omitempty"`
	CommunityUID   string   `json:"community_uid" validate:"required"`
	PostUID        string   `json:"post_uid" validate:"required"`
	PostText       *string  `json:"post_text" validate:"required"`
}
