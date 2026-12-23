package domain

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"strconv"
	"time"
)

// OnlineConfScope определяет область применения конфигурации или feature flag
type OnlineConfScope string

const (
	OnlineConfScopeFrontend  OnlineConfScope = "frontend"
	OnlineConfScopeAuth      OnlineConfScope = "auth"
	OnlineConfScopeUser      OnlineConfScope = "user"
	OnlineConfScopePosts     OnlineConfScope = "posts"
	OnlineConfScopeCommunity OnlineConfScope = "community"
	OnlineConfScopeBackend   OnlineConfScope = "backend"
)

// OnlineConfEntryKind определяет тип записи OnlineConf
type OnlineConfEntryKind string

const (
	OnlineConfEntryConfig OnlineConfEntryKind = "config"
	OnlineConfEntryFlag   OnlineConfEntryKind = "flag"
)

// OnlineConfFlagTargetMode определяет принудительное правило раскатки feature flag
type OnlineConfFlagTargetMode string

const (
	OnlineConfTargetInclude OnlineConfFlagTargetMode = "include"
	OnlineConfTargetExclude OnlineConfFlagTargetMode = "exclude"
)

// OnlineConfEntry описывает конфигурационный ключ или feature flag
type OnlineConfEntry struct {
	ID                 int64               `json:"-"`
	UID                string              `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Scope              OnlineConfScope     `json:"scope" example:"posts"`
	Name               string              `json:"name" example:"max_text_length"`
	Kind               OnlineConfEntryKind `json:"kind" example:"config"`
	Value              json.RawMessage     `json:"value,omitempty" swaggertype:"object"`
	Rollout            *int                `json:"rollout,omitempty" example:"20"`
	Include            []string            `json:"include,omitempty"`
	Exclude            []string            `json:"exclude,omitempty"`
	CreatedByProfileID int64               `json:"-"`
	UpdatedByProfileID int64               `json:"-"`
	CreatedAt          time.Time           `json:"created_at"`
	UpdatedAt          *time.Time          `json:"updated_at,omitempty"`
}

// OnlineConfEntriesResponse содержит список конфигураций и feature flags для административного API.
//
//easyjson:json
type OnlineConfEntriesResponse struct {
	Entries []OnlineConfEntry `json:"entries"`
}

// CreateOnlineConfEntryRequest содержит данные новой конфигурации или feature flag.
//
//easyjson:json
type CreateOnlineConfEntryRequest struct {
	Scope   OnlineConfScope     `json:"scope" example:"posts"`
	Name    string              `json:"name" example:"max_text_length"`
	Kind    OnlineConfEntryKind `json:"kind" example:"config"`
	Value   json.RawMessage     `json:"value,omitempty" swaggertype:"object"`
	Rollout *int                `json:"rollout,omitempty" example:"20"`
	Include []string            `json:"include,omitempty"`
	Exclude []string            `json:"exclude,omitempty"`
}

// UpdateOnlineConfEntryRequest содержит изменяемые поля существующей записи.
//
//easyjson:json
type UpdateOnlineConfEntryRequest struct {
	Value   *json.RawMessage `json:"value,omitempty" swaggertype:"object"`
	Rollout *int             `json:"rollout,omitempty" example:"20"`
	Include *[]string        `json:"include,omitempty"`
	Exclude *[]string        `json:"exclude,omitempty"`
}

// GrantOnlineConfAdminRequest содержит UUID профиля, которому выдаётся доступ к админке.
//
//easyjson:json
type GrantOnlineConfAdminRequest struct {
	ProfileUID string `json:"profile_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
}

// OnlineConfAdmin описывает дополнительного администратора OnlineConf.
type OnlineConfAdmin struct {
	ProfileUID  string    `json:"profile_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	CreatedAt   time.Time `json:"created_at"`
	IsBootstrap bool      `json:"is_bootstrap"`
}

// OnlineConfAdminsResponse содержит всех пользователей с доступом к OnlineConf.
//
//easyjson:json
type OnlineConfAdminsResponse struct {
	Admins []OnlineConfAdmin `json:"admins"`
}

// FeatureFlagEvaluationResponse содержит результат применения feature flag к пользователю.
//
//easyjson:json
type FeatureFlagEvaluationResponse struct {
	Scope      OnlineConfScope `json:"scope" example:"posts"`
	Name       string          `json:"name" example:"likes_enabled"`
	ProfileUID string          `json:"profile_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Enabled    bool            `json:"enabled"`
	Reason     string          `json:"reason" example:"rollout" enums:"exclude,include,rollout"`
	Rollout    int             `json:"rollout" example:"20"`
	Bucket     int             `json:"bucket" example:"12"`
}

// OnlineConfFlagTarget содержит внутренние и публичные данные пользователя для раскатки флага
type OnlineConfFlagTarget struct {
	ProfileID  int64                    `json:"-"`
	ProfileUID string                   `json:"profile_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Mode       OnlineConfFlagTargetMode `json:"mode" example:"include"`
}

// OnlineConfFlagSnapshot содержит данные feature flag для продуктового сервиса
type OnlineConfFlagSnapshot struct {
	Rollout    int     `json:"rollout" example:"20"`
	IncludeIDs []int64 `json:"include_ids"`
	ExcludeIDs []int64 `json:"exclude_ids"`
}

// OnlineConfSnapshot содержит конфигурации и флаги одного scope для кеширования сервисом
type OnlineConfSnapshot struct {
	Scope   OnlineConfScope                   `json:"scope" example:"posts"`
	Configs map[string]json.RawMessage        `json:"configs"`
	Flags   map[string]OnlineConfFlagSnapshot `json:"flags"`
}

// FeatureFlagBucket возвращает постоянную корзину пользователя от 0 до 99.
// Одинаковая пара пользователя и флага всегда попадёт в одну и ту же корзину.
func FeatureFlagBucket(profileID int64, scope OnlineConfScope, name string) int {
	value := string(scope) + "/" + name + ":" + strconv.FormatInt(profileID, 10)
	digest := sha256.Sum256([]byte(value))
	return int(binary.BigEndian.Uint64(digest[:8]) % 100)
}
