package socialprivacy

import (
	"context"
	"kvmm/internal/domain"
	"strings"
)

type object = map[string]any

type policyRepository interface {
	Policies(context.Context, int64, []string) ([]domain.SocialPrivacyPolicy, error)
}

type UseCase struct{ policies policyRepository }

func New(policies policyRepository) *UseCase { return &UseCase{policies: policies} }

func walk(data any, visit func(object)) {
	switch node := data.(type) {
	case object:
		visit(node)
		for _, v := range node {
			walk(v, visit)
		}
	case []any:
		for _, v := range node {
			walk(v, visit)
		}
	}
}
func subject(node object) string {
	if _, ok := node["nickname"]; ok {
		uid, _ := node["uid"].(string)
		return uid
	}
	if _, ok := node["interests"]; ok {
		uid, _ := node["profile_uid"].(string)
		return strings.ToLower(uid)
	}
	uid, _ := node["author_profile_uid"].(string)
	return uid
}

func (u *UseCase) Project(ctx context.Context, path, preview string, data any, viewerID func() int64) bool {
	var ids []string
	walk(data, func(o object) {
		if uid := subject(o); uid != "" {
			ids = append(ids, uid)
		}
	})
	var subscriptions string
	if rest, ok := strings.CutPrefix(path, "/api/communities/subscriptions/"); ok {
		subscriptions = strings.ToLower(rest)
		ids = append(ids, subscriptions)
	}
	if len(ids) == 0 {
		return true
	}
	viewer := viewerID()
	items, err := u.policies.Policies(ctx, viewer, ids)
	if err != nil {
		return false
	}
	policies := map[string]domain.SocialPrivacyPolicy{}
	for _, item := range items {
		p := item.WithPreview(preview)
		policies[item.UID] = p
	}
	if subscriptions != "" {
		p, ok := policies[subscriptions]
		if !ok || !p.CanView("communities") {
			if o, ok := data.(object); ok {
				clear(o)
				o["communities"] = []any{}
				o["has_more"] = false
			}
		}
	}
	walk(data, func(o object) {
		uid := subject(o)
		if uid == "" {
			return
		}
		p, ok := policies[uid]
		if !ok {
			p.Blocked = true
		}
		if p.Blocked {
			for _, key := range []string{"online", "is_online", "last_seen", "last_active", "age", "common_count"} {
				delete(o, key)
			}
			if _, ok := o["nickname"]; ok {
				o["interaction_disabled"] = true
				if p.Mine {
					o["blocked_by_me"] = true
				}
			}
		}
		if !p.Owner {
			delete(o, "email")
			delete(o, "phone_number")
		}
		for _, key := range []string{"profile_name", "surname", "patronymic", "gender", "birthday", "bio", "city", "education", "workplace"} {
			if !p.CanView(key) {
				delete(o, key)
			}
		}
		if _, ok := o["nickname"]; ok && path == "/api/profiles/find" && p.Age != nil && p.CanView("age") {
			o["age"] = *p.Age
		}
		if _, ok := o["interests"]; ok && !p.CanView("interests") {
			o["interests"] = []any{}
		}
		if author, ok := o["author"].(object); ok && author["type"] != "community" && (!p.CanView("surname") || !p.CanView("profile_name")) {
			author["name"] = p.Nickname
		}
		if nested, ok := o["profile"].(object); ok && !policies[subject(nested)].CanView("friends") {
			delete(o, "common_count")
		}
	})
	if path == "/api/profiles/popular" || path == "/api/relationships/suggestions" || path == "/api/profiles/search" {
		if o, ok := data.(object); ok {
			if list, ok := o["profiles"].([]any); ok {
				keep := list[:0]
				for _, v := range list {
					u, _ := v.(object)
					if nested, ok := u["profile"].(object); ok {
						u = nested
					}
					if !policies[subject(u)].Blocked {
						keep = append(keep, v)
					}
				}
				o["profiles"] = keep
			}
		}
	}
	if path == "/api/profiles/search" {
		if o, ok := data.(object); ok {
			q, _ := o["query"].(string)
			list, _ := o["profiles"].([]any)
			out := []any{}
			for _, v := range list {
				u, _ := v.(object)
				p := policies[subject(u)]
				if !p.CanView("profile_name") || !p.CanView("surname") || !p.CanView("patronymic") {
					var visible string
					for _, k := range []string{"nickname", "profile_name", "surname", "patronymic"} {
						if s, ok := u[k].(string); ok {
							visible += s + " "
						}
					}
					if !strings.Contains(strings.ToLower(visible), strings.ToLower(q)) {
						continue
					}
				}
				out = append(out, v)
			}
			o["profiles"] = out
		}
	}
	return true
}
