package social

import (
	"bytes"
	"encoding/json"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/repository"
	"kvmm/internal/usecase/session"
	"net/http"
	"strings"
)

type object = map[string]any
type response struct {
	http.ResponseWriter
	body   bytes.Buffer
	status int
}

func (b *response) WriteHeader(n int)           { b.status = n }
func (b *response) Write(p []byte) (int, error) { return b.body.Write(p) }

// Protect applies one batched policy lookup to nested profiles, including reposts
// and comments. Never buffer media, upgrades or the account owner's settings.
func Protect(next http.Handler, db *repository.Pool, sessions *session.UseCase) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/api/media/") || strings.HasPrefix(path, "/api/attachments") || path == "/api/chats/ws" || strings.HasPrefix(path, "/api/profile/") || path == "/api/posts/runtime" {
			next.ServeHTTP(w, r)
			return
		}
		b := &response{ResponseWriter: w, status: 200}
		next.ServeHTTP(b, r)
		if b.status == 200 || b.status == 201 {
			if strings.HasPrefix(b.Header().Get("Content-Type"), "application/json") {
				var data any
				dec := json.NewDecoder(&b.body)
				dec.UseNumber()
				if dec.Decode(&data) != nil || !project(r, data, db, sessions) {
					helpers.WriteError(w, 500, "privacy_error", "Не удалось проверить доступ")
					return
				}
				w.Header().Set("Cache-Control", "private, no-store")
				helpers.WriteJSON(w, b.status, data)
				return
			}
		}
		w.WriteHeader(b.status)
		_, _ = w.Write(b.body.Bytes())
	})
}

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

type policy struct {
	owner, friend, blocked, mine bool
	visibility                   map[string]string
	nickname                     string
	age                          *int
}

func (p policy) visible(key string) bool {
	v := p.visibility[key]
	return p.owner || (!p.blocked && (v == "" || v == "all" || v == "friends" && p.friend))
}
func project(r *http.Request, data any, db *repository.Pool, sessions *session.UseCase) bool {
	var ids []string
	walk(data, func(o object) {
		if uid := subject(o); uid != "" {
			ids = append(ids, uid)
		}
	})
	var subscriptions string
	if rest, ok := strings.CutPrefix(r.URL.Path, "/api/communities/subscriptions/"); ok {
		subscriptions = strings.ToLower(rest)
		ids = append(ids, subscriptions)
	}
	if len(ids) == 0 {
		return true
	}
	var viewer int64
	if token := helpers.SessionCookie(r); token != "" {
		if id, _, err := sessions.Read(token); err == nil {
			viewer = id
		}
	}
	rows, err := db.Query(r.Context(), `SELECT p.uid::text,p.id=$1,are_friends(p.id,$1),is_blocked(p.id,$1),EXISTS(SELECT FROM profile_block WHERE owner_id=$1 AND target_id=p.id),p.nickname,
 date_part('year',age(current_date,p.birthday))::int,COALESCE(to_jsonb(v)-'profile_id'-'updated_at','{}'::jsonb)
 FROM profile p LEFT JOIN profile_privacy v ON p.id=v.profile_id WHERE p.uid=ANY($2::uuid[]) AND p.deleted_at IS NULL`, viewer, ids)
	if err != nil {
		return false
	}
	defer rows.Close()
	policies := map[string]policy{}
	for rows.Next() {
		var uid string
		var p policy
		if rows.Scan(&uid, &p.owner, &p.friend, &p.blocked, &p.mine, &p.nickname, &p.age, &p.visibility) != nil {
			return false
		}
		if mode := r.URL.Query().Get("preview"); p.owner && (mode == "friend" || mode == "public") {
			p.owner = false
			p.friend = mode == "friend"
		}
		policies[uid] = p
	}
	if rows.Err() != nil {
		return false
	}
	if subscriptions != "" {
		p, ok := policies[subscriptions]
		if !ok || !p.visible("communities") {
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
			p.blocked = true
		}
		if p.blocked {
			for _, key := range []string{"online", "is_online", "last_seen", "last_active", "age", "common_count"} {
				delete(o, key)
			}
			if _, ok := o["nickname"]; ok {
				o["interaction_disabled"] = true
				if p.mine {
					o["blocked_by_me"] = true
				}
			}
		}
		if !p.owner {
			delete(o, "email")
			delete(o, "phone_number")
		}
		for _, key := range []string{"profile_name", "surname", "patronymic", "gender", "birthday", "bio", "city", "education", "workplace"} {
			if !p.visible(key) {
				delete(o, key)
			}
		}
		if _, ok := o["nickname"]; ok && r.URL.Path == "/api/profiles/find" && p.age != nil && p.visible("age") {
			o["age"] = *p.age
		}
		if _, ok := o["interests"]; ok && !p.visible("interests") {
			o["interests"] = []any{}
		}
		if author, ok := o["author"].(object); ok && author["type"] != "community" && (!p.visible("surname") || !p.visible("profile_name")) {
			author["name"] = p.nickname
		}
		if nested, ok := o["profile"].(object); ok && !policies[subject(nested)].visible("friends") {
			delete(o, "common_count")
		}
	})
	if r.URL.Path == "/api/profiles/popular" || r.URL.Path == "/api/relationships/suggestions" || r.URL.Path == "/api/profiles/search" {
		if o, ok := data.(object); ok {
			if list, ok := o["profiles"].([]any); ok {
				keep := list[:0]
				for _, v := range list {
					u, _ := v.(object)
					if nested, ok := u["profile"].(object); ok {
						u = nested
					}
					if !policies[subject(u)].blocked {
						keep = append(keep, v)
					}
				}
				o["profiles"] = keep
			}
		}
	}
	if r.URL.Path == "/api/profiles/search" {
		if o, ok := data.(object); ok {
			q, _ := o["query"].(string)
			list, _ := o["profiles"].([]any)
			out := []any{}
			for _, v := range list {
				u, _ := v.(object)
				p := policies[subject(u)]
				if !p.visible("profile_name") || !p.visible("surname") || !p.visible("patronymic") {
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
