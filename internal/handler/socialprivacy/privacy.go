package socialprivacy

import (
	"net/http"
	"strings"

	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	"kvmm/internal/usecase/session"
)

// Protect supplies a viewer before fetching public data, including nested authors.
func Protect(next http.Handler, sessions *session.UseCase) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if !strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/api/media/") || strings.HasPrefix(path, "/api/attachments") || path == "/api/chats/ws" || strings.HasPrefix(path, "/api/profile/") || path == "/api/posts/runtime" {
			next.ServeHTTP(w, r)
			return
		}
		viewer := domain.PrivacyViewer{Preview: r.URL.Query().Get("preview")}
		if token := helpers.SessionCookie(r); token != "" {
			if id, _, err := sessions.Read(token); err == nil {
				viewer.ID = id
			}
		}
		w.Header().Set("Cache-Control", "private, no-store")
		next.ServeHTTP(w, r.WithContext(domain.WithPrivacyViewer(r.Context(), viewer)))
	})
}
