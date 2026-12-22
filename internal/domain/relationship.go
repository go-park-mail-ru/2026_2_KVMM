package domain

import "time"

type RelationshipStatus string

const (
	RelationshipRequest  RelationshipStatus = "request"
	RelationshipAccept   RelationshipStatus = "accepted"
	RelationshipCanceled RelationshipStatus = "canceled"
)

const (
	RelationshipTypeFriendship = "friendship"
	RelationshipTypeFamily     = "family"
)

// ProfileRelationship — направленная связь между профилями
//
//easyjson:json
type ProfileRelationship struct {
	ProfileIDMaster     int64              `json:"-"`
	ProfileUIDMaster    string             `json:"profile_uid_master,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	ProfileIDSlave      int64              `json:"-"`
	ProfileUIDSlave     string             `json:"profile_uid_slave,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Profile             ShortProfile       `json:"profile"`
	RelationshipsStatus RelationshipStatus `json:"relationships_status" example:"request" enums:"request,accepted,canceled"`
	RelationshipsType   string             `json:"relationships_type" example:"friendship" enums:"friendship,family"`
	CreatedAt           time.Time          `json:"created_at" example:"2026-01-01T12:00:00Z"`
	UpdatedAt           *time.Time         `json:"updated_at,omitempty" example:"2026-01-02T12:00:00Z"`
	DeletedAt           *time.Time         `json:"deleted_at,omitempty"`
}

// CreateRelationshipRequest — отправка запроса на произвольный вид связи
//
//easyjson:json
type CreateRelationshipRequest struct {
	ProfileIDSlave    int64  `json:"-"`
	ProfileUIDSlave   string `json:"profile_uid_slave" example:"550e8400-e29b-41d4-a716-446655440000" validate:"required"`
	RelationshipsType string `json:"relationships_type" example:"friendship" enums:"friendship,family" validate:"required,max=32"`
}

// ListRelationshipsRequest — параметры фильтрации и пагинации списка связей
//
//easyjson:json
type ListRelationshipsRequest struct {
	RelationshipsStatus RelationshipStatus `json:"relationships_status,omitempty" example:"accepted"`
	RelationshipsType   string             `json:"relationships_type,omitempty" example:"friendship" enums:"friendship,family"`
	Cursor              string             `json:"cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Limit               int                `json:"limit" example:"10"`
}

// CancleRelationshipRequest — удаление связи или отмена исходящего запроса
//
//easyjson:json
type CancleRelationshipRequest struct {
	ProfileID         int64  `json:"-"`
	ProfileUID        string `json:"profile_uid" validate:"required"`
	RelationshipsType string `json:"relationships_type" example:"friendship" enums:"friendship,family" validate:"required,max=32"`
}

// AcceptRelationshipRequest — подтверждение входящего запроса на связь
//
//easyjson:json
type AcceptRelationshipRequest struct {
	ProfileID         int64  `json:"-"`
	ProfileUID        string `json:"profile_uid" validate:"required"`
	RelationshipsType string `json:"relationships_type" example:"friendship" enums:"friendship,family" validate:"required,max=32"`
}

// RelationshipsResponse — результат получения списка связей
//
//easyjson:json
type RelationshipsResponse struct {
	Relationships []ProfileRelationship `json:"relationships"`
	Cursor        string                `json:"cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Limit         int                   `json:"limit" example:"10"`
	HasMore       bool                  `json:"has_more" example:"true"`
	NextCursor    string                `json:"next_cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
}

// RelationshipSuggestion — профиль пользователя, которому можно отправить запрос на связь
type RelationshipSuggestion struct {
	Profile     ShortProfile `json:"profile"`
	CommonCount *int64       `json:"common_count,omitempty" example:"5"`
}

// RelationshipSuggestionsResponse — ответ со списком возможных получателей связи
//
//easyjson:json
type RelationshipSuggestionsResponse struct {
	Profiles   []RelationshipSuggestion `json:"profiles"`
	Cursor     string                   `json:"cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
	Limit      int                      `json:"limit" example:"10"`
	HasMore    bool                     `json:"has_more" example:"true"`
	NextCursor string                   `json:"next_cursor,omitempty" example:"550e8400-e29b-41d4-a716-446655440000"`
}

// RelationshipTypes — типы отношений пользователя
//
//easyjson:json
type RelationshipTypes struct {
	RelationshipsTypes []string `json:"relationships_types" validate:"required" example:"friendship,family"`
}
