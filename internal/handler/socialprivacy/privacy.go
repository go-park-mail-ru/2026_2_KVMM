package socialprivacy

import (
	"bytes"
	"encoding/json"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/usecase/session"
	socialprivacy "kvmm/internal/usecase/socialprivacy"
	"net/http"
	"strings"
)

type response struct {
	http.ResponseWriter
	body   bytes.Buffer
	status int
}

func (b *response) WriteHeader(n int)           { b.status = n }
func (b *response) Write(p []byte) (int, error) { return b.body.Write(p) }

// Protect applies one batched policy lookup to nested profiles, including reposts
// and comments. Never buffer media, upgrades or the account owner's settings.
func Protect(next http.Handler, privacy *socialprivacy.UseCase, sessions *session.UseCase) http.Handler {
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
				if dec.Decode(&data) != nil || !privacy.Project(r.Context(), r.URL.Path, r.URL.Query().Get("preview"), data, func() int64 {
					if token := helpers.SessionCookie(r); token != "" {
						if id, _, err := sessions.Read(token); err == nil {
							return id
						}
					}
					return 0
				}) {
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
