package httpapi

import (
	"net/http"

	"kvmm/internal/config"
	"kvmm/internal/handler/community"
	"kvmm/internal/handler/feed"
	"kvmm/internal/handler/posts"
	"kvmm/internal/handler/relationship"
	searchhandler "kvmm/internal/handler/search"
	"kvmm/internal/logging"
	"kvmm/internal/metrics"

	"github.com/gorilla/mux"
	"go.uber.org/zap"
)

// обработчики приложения
type Dependencies struct {
	Config       config.Config
	ServiceName  string
	Feed         *feed.FeedHandler
	Posts        *posts.PostHandler
	Search       *searchhandler.Handler
	Communities  *community.Handler
	Relationship *relationship.FriendsHandler
}

// NewRouter создаёт маршрутизатор API на основе gorilla/mux
func NewRouter(deps Dependencies) http.Handler {
	appConfig := deps.Config
	if appConfig.HTTP.Addr == "" {
		appConfig = config.Default()
	}
	router := mux.NewRouter()
	router.Use(metrics.RouteMiddleware)

	if deps.Search != nil {
		router.HandleFunc("/api/communities/search", deps.Search.Communities).Methods(http.MethodGet)
	}
	if deps.Feed != nil {
		router.HandleFunc("/api/feed", deps.Feed.List).Methods(http.MethodGet)
	}
	if deps.Posts != nil {
		router.HandleFunc("/api/posts/runtime", deps.Posts.Runtime).Methods(http.MethodGet)
		router.HandleFunc("/api/posts/create", deps.Posts.Create).Methods(http.MethodPost)
		router.HandleFunc("/api/posts/repost", deps.Posts.Repost).Methods(http.MethodPost)
		router.HandleFunc("/api/posts/repost", deps.Posts.RemoveRepost).Methods(http.MethodDelete)
		router.HandleFunc("/api/posts/delete", deps.Posts.Delete).Methods(http.MethodDelete)
		router.HandleFunc("/api/posts/update", deps.Posts.Update).Methods(http.MethodPatch)
		router.HandleFunc("/api/posts/user", deps.Posts.UserPosts).Methods(http.MethodGet)
		router.HandleFunc("/api/posts/{uid}/like", deps.Posts.Like).Methods(http.MethodPut)
		router.HandleFunc("/api/posts/{uid}/like", deps.Posts.Unlike).Methods(http.MethodDelete)
		router.HandleFunc("/api/posts/{uid}/likes", deps.Posts.Likers).Methods(http.MethodGet)
		router.HandleFunc("/api/posts/{uid}/comments", deps.Posts.Comments).Methods(http.MethodGet)
		router.HandleFunc("/api/posts/{uid}/comments", deps.Posts.CreateComment).Methods(http.MethodPost)
		router.HandleFunc("/api/community-posts/create", deps.Posts.CreateCommunity).Methods(http.MethodPost)
		router.HandleFunc("/api/community-posts/update", deps.Posts.UpdateCommunity).Methods(http.MethodPatch)
		router.HandleFunc("/api/community-posts/delete", deps.Posts.DeleteCommunity).Methods(http.MethodDelete)
		router.HandleFunc("/api/community-posts/list", deps.Posts.ListCommunity).Methods(http.MethodGet)
		router.HandleFunc("/api/community-posts/suggestions", deps.Posts.SuggestCommunityPost).Methods(http.MethodPost)
		router.HandleFunc("/api/community-posts/suggestions", deps.Posts.ListSuggestedCommunityPosts).Methods(http.MethodGet)
		router.HandleFunc("/api/community-posts/suggestions/approve", deps.Posts.ApproveSuggestedCommunityPost).Methods(http.MethodPatch)
		router.HandleFunc("/api/community-posts/suggestions/reject", deps.Posts.RejectSuggestedCommunityPost).Methods(http.MethodDelete)
	}
	if deps.Communities != nil {
		router.HandleFunc("/api/communities", deps.Communities.Create).Methods(http.MethodPost)
		router.HandleFunc("/api/communities", deps.Communities.List).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/popular", deps.Communities.Popular).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/subscriptions", deps.Communities.Subscriptions).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/subscriptions/{profile_uid}", deps.Communities.ProfileSubscriptions).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/{uid}/subscribe", deps.Communities.Subscribe).Methods(http.MethodPost)
		router.HandleFunc("/api/communities/{uid}/subscribe", deps.Communities.Unsubscribe).Methods(http.MethodDelete)
		router.HandleFunc("/api/communities/{uid}/admins", deps.Communities.AssignAdmin).Methods(http.MethodPost, http.MethodDelete)
		router.HandleFunc("/api/communities/{uid}/admins", deps.Communities.ListAdmins).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/{uid}/members", deps.Communities.ListMembers).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/{uid}/avatar", deps.Communities.UploadAvatar).Methods(http.MethodPost)
		router.HandleFunc("/api/communities/{uid}/subscribers", deps.Communities.Subscribers).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/{uid}/topics", deps.Communities.Topics).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/{uid}/topics", deps.Communities.AddTopic).Methods(http.MethodPost)
		router.HandleFunc("/api/communities/{uid}/topics/{topic_uid}", deps.Communities.DeleteTopic).Methods(http.MethodDelete)
		router.HandleFunc("/api/communities/{uid}", deps.Communities.Read).Methods(http.MethodGet)
		router.HandleFunc("/api/communities/{uid}", deps.Communities.Update).Methods(http.MethodPatch)
		router.HandleFunc("/api/communities/{uid}", deps.Communities.Delete).Methods(http.MethodDelete)
	}
	if deps.Relationship != nil {
		router.HandleFunc("/api/relationships/list", deps.Relationship.List).Methods(http.MethodGet)
		router.HandleFunc("/api/relationships/typeslist", deps.Relationship.TypesList).Methods(http.MethodGet)
		router.HandleFunc("/api/relationships/create", deps.Relationship.Create).Methods(http.MethodPost)
		router.HandleFunc("/api/relationships/cancle", deps.Relationship.Cancle).Methods(http.MethodDelete)
		router.HandleFunc("/api/relationships/accept", deps.Relationship.Accept).Methods(http.MethodPatch)
		router.HandleFunc("/api/relationships/requests", deps.Relationship.Requests).Methods(http.MethodGet)
		router.HandleFunc("/api/relationships/suggestions", deps.Relationship.Suggestions).Methods(http.MethodGet)
	}

	router.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(`{"status":"cicd (run4)-ok"}`)); err != nil {
			logging.Logger().Error("health response write failed", zap.Error(err))
		}
	}).Methods(http.MethodGet)

	serviceName := deps.ServiceName
	if serviceName == "" {
		serviceName = "backend"
	}
	router.Handle("/metrics", metrics.Handler()).Methods(http.MethodGet)
	return metrics.HTTPMiddleware(serviceName, requestIDMiddleware(accessLogger(recoveryMiddleware(cors(router, appConfig.Frontend.Origin)))))
}

// cors добавляет CORS-заголовки и обрабатывает preflight-запросы
func cors(next http.Handler, configuredOrigin string) http.Handler {
	allowedOrigin := configuredOrigin
	if allowedOrigin == "" {
		allowedOrigin = "http://localhost:8001"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (origin == allowedOrigin || allowedOrigin == "*") {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Expose-Headers", logging.RequestIDHeader)
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-CSRF-Token")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
