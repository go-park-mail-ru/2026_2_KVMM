package domain

import "testing"

func TestMessageRestriction(t *testing.T) {
	p := SocialPrivacyPolicy{Visibility: map[string]string{"messages": "friends"}}
	if p.ProjectProfile(Profile{}, "").Profile.MessageRestriction != "friends" ||
		p.ProjectShortProfile(ShortProfile{}, "").MessageRestriction != "friends" {
		t.Fatal("strangers must see the friends-only restriction")
	}
	p.Friend = true
	if p.ProjectProfile(Profile{}, "").Profile.MessageRestriction != "" {
		t.Fatal("friends can write")
	}
	p.Visibility["messages"] = "nobody"
	if p.ProjectShortProfile(ShortProfile{}, "").MessageRestriction != "nobody" {
		t.Fatal("messages disabled for everyone")
	}
	p.MessageAllowed = true
	if p.ProjectProfile(Profile{}, "").Profile.MessageRestriction != "" {
		t.Fatal("active weekly chat allows messages")
	}
}

func TestSocialPrivacyVisibility(t *testing.T) {
	for _, tc := range []struct {
		name  string
		p     SocialPrivacyPolicy
		field string
		want  bool
	}{
		{"owner", SocialPrivacyPolicy{Owner: true, Blocked: true, Visibility: map[string]string{"bio": "self"}}, "bio", true},
		{"public default", SocialPrivacyPolicy{}, "bio", true},
		{"public all", SocialPrivacyPolicy{Visibility: map[string]string{"bio": "all"}}, "bio", true},
		{"friend", SocialPrivacyPolicy{Friend: true, Visibility: map[string]string{"bio": "friends"}}, "bio", true},
		{"stranger", SocialPrivacyPolicy{Visibility: map[string]string{"bio": "friends"}}, "bio", false},
		{"blocked", SocialPrivacyPolicy{Friend: true, Blocked: true, Visibility: map[string]string{"bio": "all"}}, "bio", false},
		{"self", SocialPrivacyPolicy{Visibility: map[string]string{"bio": "self"}}, "bio", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.p.CanView(tc.field); got != tc.want {
				t.Fatalf("CanView = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSocialPrivacyPreview(t *testing.T) {
	owner := SocialPrivacyPolicy{Owner: true, Visibility: map[string]string{"bio": "friends"}}
	if p := owner.WithPreview("friend"); p.Owner || !p.Friend || !p.CanView("bio") {
		t.Fatalf("friend preview: %+v", p)
	}
	if p := owner.WithPreview("public"); p.Owner || p.Friend || p.CanView("bio") {
		t.Fatalf("public preview: %+v", p)
	}
	if !owner.WithPreview("other").Owner {
		t.Fatal("unknown preview changed owner")
	}
	stranger := SocialPrivacyPolicy{Friend: false}
	if stranger.WithPreview("friend").Friend {
		t.Fatal("preview elevated non-owner")
	}
}

func TestProjectProfile(t *testing.T) {
	secret := "private"
	profile := Profile{UID: "uid", Nickname: "name", Email: &secret, ProfileName: &secret, Surname: &secret, City: &secret}
	p := SocialPrivacyPolicy{Visibility: map[string]string{"profile_name": "friends", "surname": "self", "city": "self"}}
	guest := p.ProjectProfile(profile, "")
	if guest.Profile.Email != nil || guest.Profile.ProfileName != nil || guest.Profile.Surname != nil || guest.Profile.City != nil || !guest.ProfileNameHidden || !guest.SurnameHidden {
		t.Fatalf("guest: %+v", guest)
	}
	friend := SocialPrivacyPolicy{Friend: true, Visibility: p.Visibility}.ProjectProfile(profile, "")
	if friend.Profile.ProfileName == nil || friend.Profile.Surname != nil || friend.ProfileNameHidden || !friend.SurnameHidden {
		t.Fatalf("friend: %+v", friend)
	}
	owner := SocialPrivacyPolicy{Owner: true, Visibility: p.Visibility}.ProjectProfile(profile, "")
	if owner.Profile.Email == nil || owner.Profile.City == nil || owner.ProfileNameHidden || owner.SurnameHidden {
		t.Fatalf("owner: %+v", owner)
	}
	blocked := SocialPrivacyPolicy{Blocked: true, Mine: true}.ProjectProfile(profile, "")
	if !blocked.InteractionDisabled || !blocked.BlockedByMe || blocked.Profile.ProfileName != nil {
		t.Fatalf("blocked: %+v", blocked)
	}
}
