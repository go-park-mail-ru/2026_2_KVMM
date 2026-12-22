package domain

// SocialPrivacyPolicy содержит настройки видимости одного профиля для зрителя.
type SocialPrivacyPolicy struct {
	UID                          string
	Owner, Friend, Blocked, Mine bool
	Nickname                     string
	Age                          *int
	Visibility                   map[string]string
}
