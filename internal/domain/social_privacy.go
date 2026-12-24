package domain

// SocialPrivacyPolicy содержит настройки видимости одного профиля для зрителя.
type SocialPrivacyPolicy struct {
	UID                          string
	Owner, Friend, Blocked, Mine bool
	MessageAllowed               bool
	Nickname                     string
	Age                          *int
	Visibility                   map[string]string
}

// WithPreview возвращает политику глазами выбранной аудитории владельца.
func (p SocialPrivacyPolicy) WithPreview(preview string) SocialPrivacyPolicy {
	if p.Owner && (preview == "friend" || preview == "public") {
		p.Owner = false
		p.Friend = preview == "friend"
		p.MessageAllowed = false
	}
	return p
}

func (p SocialPrivacyPolicy) messageRestriction() string {
	if p.Blocked || p.MessageAllowed || p.CanView("messages") {
		return ""
	}
	return p.Visibility["messages"]
}

// CanView проверяет видимость поля для текущего зрителя.
func (p SocialPrivacyPolicy) CanView(field string) bool {
	mode := p.Visibility[field]
	return p.Owner || (!p.Blocked && (mode == "" || mode == "all" || (mode == "friends" && p.Friend)))
}

// VisibleProfile содержит только поля профиля, разрешённые для зрителя.
type VisibleProfile struct {
	Profile             Profile
	InteractionDisabled bool
	BlockedByMe         bool
	ProfileNameHidden   bool
	SurnameHidden       bool
	PatronymicHidden    bool
}

// ProjectProfile применяет политику к типизированным данным профиля.
func (p SocialPrivacyPolicy) ProjectProfile(profile Profile, preview string) VisibleProfile {
	p = p.WithPreview(preview)
	profile.Age = nil
	if p.CanView("age") {
		profile.Age = p.Age
	}
	profile.InteractionDisabled = p.Blocked
	profile.MessageRestriction = p.messageRestriction()
	profile.BlockedByMe = p.Blocked && p.Mine
	if !p.Owner {
		profile.Email = nil
		profile.PhoneNumber = nil
	}
	if !p.CanView("profile_name") {
		profile.ProfileName = nil
	}
	if !p.CanView("surname") {
		profile.Surname = nil
	}
	if !p.CanView("patronymic") {
		profile.Patronymic = nil
	}
	if !p.CanView("gender") {
		profile.Gender = nil
	}
	if !p.CanView("birthday") {
		profile.Birthday = nil
	}
	if !p.CanView("bio") {
		profile.Bio = nil
	}
	if !p.CanView("city") {
		profile.City = nil
	}
	if !p.CanView("education") {
		profile.Education = nil
	}
	if !p.CanView("workplace") {
		profile.Workplace = nil
	}
	return VisibleProfile{Profile: profile, InteractionDisabled: p.Blocked, BlockedByMe: p.Blocked && p.Mine, ProfileNameHidden: !p.CanView("profile_name"), SurnameHidden: !p.CanView("surname"), PatronymicHidden: !p.CanView("patronymic")}
}

// ProjectShortProfile применяет политику к краткой карточке профиля.
func (p SocialPrivacyPolicy) ProjectShortProfile(profile ShortProfile, preview string) ShortProfile {
	p = p.WithPreview(preview)
	if !p.CanView("profile_name") {
		profile.ProfileName = nil
	}
	if !p.CanView("surname") {
		profile.Surname = nil
	}
	if !p.CanView("patronymic") {
		profile.Patronymic = nil
	}
	profile.InteractionDisabled = p.Blocked
	profile.MessageRestriction = p.messageRestriction()
	profile.BlockedByMe = p.Blocked && p.Mine
	return profile
}

// ProjectShortProfiles применяет политики к карточкам, скрывая поля при отсутствии политики.
func ProjectShortProfiles(profiles []ShortProfile, policies []SocialPrivacyPolicy, preview string) []ShortProfile {
	if len(profiles) == 0 {
		return profiles
	}
	byUID := make(map[string]SocialPrivacyPolicy, len(policies))
	for _, policy := range policies {
		byUID[policy.UID] = policy
	}
	out := make([]ShortProfile, len(profiles))
	for i, profile := range profiles {
		policy, ok := byUID[profile.UID]
		if !ok {
			policy = SocialPrivacyPolicy{Blocked: true}
		}
		out[i] = policy.ProjectShortProfile(profile, preview)
	}
	return out
}
