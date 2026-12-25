package domain

import "time"

const MaxAvatarSize = 10 << 20

const MaxProfileInterests = 20

type Gender string

const (
	GenderMale   Gender = "male"
	GenderFemale Gender = "female"
	GenderOther  Gender = "other"
)

// Profile — публичные данные пользователя
//
//easyjson:json
type Profile struct {
	ID                  int64      `json:"-"`
	UID                 string     `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Nickname            string     `json:"nickname" example:"ivan_petrov"`
	Age                 *int       `json:"age,omitempty"`
	InteractionDisabled bool       `json:"interaction_disabled,omitempty"`
	MessageRestriction  string     `json:"message_restriction,omitempty"`
	BlockedByMe         bool       `json:"blocked_by_me,omitempty"`
	Email               *string    `json:"email,omitempty" example:"ivan@example.com"`
	PhoneNumber         *string    `json:"phone_number,omitempty" example:"+79999999999"`
	ProfileName         *string    `json:"profile_name,omitempty" example:"Иван"`
	Surname             *string    `json:"surname,omitempty" example:"Иванов"`
	Patronymic          *string    `json:"patronymic,omitempty" example:"Иванович"`
	Gender              *Gender    `json:"gender,omitempty" example:"male" enums:"male,female,other"`
	Birthday            *time.Time `json:"birthday,omitempty" example:"2000-05-14T00:00:00Z"`
	Bio                 *string    `json:"bio,omitempty" example:"hi!"`
	City                *string    `json:"city,omitempty" example:"Москва"`
	Education           *string    `json:"education,omitempty" example:"МГУ"`
	Workplace           *string    `json:"workplace,omitempty" example:"ООО Пример"`
	AvatarURLs          []string   `json:"avatar_urls,omitempty" example:"/api/media/avatar1.png"`
	CreatedAt           time.Time  `json:"created_at" example:"2026-01-01T12:00:00Z"`
	UpdatedAt           *time.Time `json:"updated_at,omitempty" example:"2026-01-02T12:00:00Z"`
	DeletedAt           *time.Time `json:"deleted_at,omitempty"`
}

//easyjson:json
type ShortProfile struct {
	ID                  int64   `json:"-" example:"1"`
	UID                 string  `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Nickname            string  `json:"nickname" example:"ivan_petrov"`
	ProfileName         *string `json:"profile_name,omitempty" example:"Иван"`
	Surname             *string `json:"surname,omitempty" example:"Иванов"`
	Patronymic          *string `json:"patronymic,omitempty" example:"Иванович"`
	AvatarURL           *string `json:"avatar_url,omitempty" example:"/api/media/avatar1.png"`
	InteractionDisabled bool    `json:"interaction_disabled,omitempty"`
	MessageRestriction  string  `json:"message_restriction,omitempty"`
	BlockedByMe         bool    `json:"blocked_by_me,omitempty"`
}

// PopularProfilesResponse содержит страницу пользователей, отсортированных по социальной популярности.
//
//easyjson:json
type PopularProfilesResponse struct {
	Profiles   []ShortProfile `json:"profiles"`
	Cursor     string         `json:"cursor,omitempty"`
	Limit      int            `json:"limit"`
	HasMore    bool           `json:"has_more"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// UpdateProfileRequest — поля, которые можно изменить в профиле
//
//easyjson:json
type UpdateProfileRequest struct {
	Nickname    *string `json:"nickname,omitempty" example:"ivan67" validate:"omitempty,min=4,max=32"`
	Email       *string `json:"email,omitempty" example:"ivan@example.com" validate:"omitempty,max=254"`
	PhoneNumber *string `json:"phone_number,omitempty" example:"+79999999999" validate:"omitempty"`

	Password        *string `json:"password,omitempty" example:"sjkdfhgs4536njbjjkh" validate:"omitempty,min=8,max=64"`
	ConfirmPassword *string `json:"confirm_password,omitempty" example:"sjkdfhgs4536njbjjkh" validate:"omitempty"`

	ProfileName *string `json:"profile_name,omitempty" example:"Иван" validate:"omitempty,min=2,max=32"`
	Surname     *string `json:"surname,omitempty" example:"Иванов" validate:"omitempty,min=2,max=32"`
	Patronymic  *string `json:"patronymic,omitempty" example:"Иванович" validate:"omitempty,min=2,max=32"`

	Gender    *Gender `json:"gender,omitempty" example:"male" validate:"omitempty,oneof=male female"`
	Birthday  *string `json:"birthday,omitempty" example:"2000-05-14" validate:"omitempty"`
	Bio       *string `json:"bio,omitempty" example:"hi!" validate:"omitempty,max=256"`
	City      *string `json:"city,omitempty" example:"Москва" validate:"omitempty,max=128"`
	Education *string `json:"education,omitempty" example:"МГУ" validate:"omitempty,max=256"`
	Workplace *string `json:"workplace,omitempty" example:"ООО Пример" validate:"omitempty,max=256"`
}

// UploadAvatarRequest содержит бинарные данные новой аватарки
type UploadAvatarRequest struct {
	Data        []byte
	ContentType string
}

// Avatar описывает загруженную аватарку пользователя
//
//easyjson:json
type Avatar struct {
	ID        int64     `json:"-"`
	UID       string    `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	URL       string    `json:"url" example:"/api/media/avatars/abc.png"`
	CreatedAt time.Time `json:"created_at" example:"2026-01-01T12:00:00Z"`
}

// AvatarsResponse содержит активные аватарки пользователя
//
//easyjson:json
type AvatarsResponse struct {
	Avatars []Avatar `json:"avatars"`
}

// Interest описывает один интерес пользователя.
//
//easyjson:json
type Interest struct {
	UID       string    `json:"uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Name      string    `json:"name" example:"Программирование"`
	CreatedAt time.Time `json:"created_at" example:"2026-01-01T12:00:00Z"`
}

// ProfileInterestsResponse содержит интересы конкретного пользователя.
//
//easyjson:json
type ProfileInterestsResponse struct {
	ProfileUID string     `json:"profile_uid" example:"550e8400-e29b-41d4-a716-446655440000"`
	Interests  []Interest `json:"interests"`
}

// CreateInterestRequest содержит новый интерес текущего пользователя.
//
//easyjson:json
type CreateInterestRequest struct {
	Name string `json:"name" example:"Программирование"`
}
