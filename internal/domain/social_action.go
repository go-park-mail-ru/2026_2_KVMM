package domain

// SocialAction содержит параметры действия в настройках и знакомствах.
//
//easyjson:json
type SocialAction struct {
	Text    string `json:"text"`
	Target  string `json:"target"`
	Action  string `json:"action"`
	ID      string `json:"id"`
	Round   int    `json:"round"`
	Guess   bool   `json:"guess"`
	Answers []int  `json:"answers"`
}

type SocialErrorKind string

const (
	SocialInvalid     SocialErrorKind = "invalid"
	SocialForbidden   SocialErrorKind = "forbidden"
	SocialStale       SocialErrorKind = "stale"
	SocialRateLimited SocialErrorKind = "rate_limited"
)

type SocialError struct {
	Kind    SocialErrorKind
	Message string
}

func (e SocialError) Error() string { return e.Message }
