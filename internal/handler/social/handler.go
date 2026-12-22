package social

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"kvmm/internal/domain"
	"kvmm/internal/handler/helpers"
	privacyhandler "kvmm/internal/handler/socialprivacy"
	"kvmm/internal/usecase/session"
	socialusecase "kvmm/internal/usecase/social"
	privacyusecase "kvmm/internal/usecase/socialprivacy"
)

type Handler struct {
	core     *socialusecase.Service
	sessions *session.UseCase
	privacy  *privacyusecase.UseCase
}

func New(core *socialusecase.Service, sessions *session.UseCase, privacy *privacyusecase.UseCase) *Handler {
	return &Handler{core: core, sessions: sessions, privacy: privacy}
}

type object = map[string]any

func decodeWeeklyAction(w http.ResponseWriter, r *http.Request, in *socialusecase.Input) error {
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(in); err != nil {
		return err
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return errors.New("invalid request")
	}
	return nil
}

func (s *Handler) Handler(next http.Handler) http.Handler {
	mux := http.NewServeMux()
	filtered := privacyhandler.Protect(next, s.privacy, s.sessions)
	mux.Handle("/", filtered)
	mux.HandleFunc("GET /api/profiles/{uid}/interests", s.interests(filtered))
	mux.HandleFunc("GET /api/profile/settings", s.serve)
	mux.HandleFunc("PATCH /api/profile/settings/{section}", s.serve)
	mux.HandleFunc("POST /api/profile/note", s.serve)
	mux.HandleFunc("POST /api/profile/safety", s.serve)
	mux.HandleFunc("GET /api/profile/weekly", s.serve)
	mux.HandleFunc("POST /api/profile/weekly", s.serve)
	mux.HandleFunc("/api/profile/interests", s.interests(next))
	mux.HandleFunc("/api/profile/interests/", s.interests(next))
	return mux
}
func (s *Handler) interests(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, _, err := s.sessions.Read(helpers.SessionCookie(r))
		opts := s.core.Snapshot()
		if err != nil {
			id = 0
		}
		if opts == nil || !opts.Flag(id, "settings") {
			if r.Method == "GET" {
				helpers.WriteJSON(w, 200, domain.ProfileInterestsResponse{ProfileUID: r.PathValue("uid"), Interests: []domain.Interest{}})
				return
			}
			helpers.WriteError(w, 403, "feature_disabled", "Интересы отключены")
			return
		}
		next.ServeHTTP(w, r)
	}
}
func (s *Handler) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	cookie := helpers.SessionCookie(r)
	id, _, err := s.sessions.Read(cookie)
	if err != nil {
		helpers.WriteError(w, 401, "unauthorized", "Войдите в аккаунт")
		return
	}
	if r.Method != "GET" {
		if _, err = s.sessions.Authorize(cookie, r.Header.Get("X-CSRF-Token")); err != nil {
			helpers.WriteError(w, 403, "csrf_failed", "Обновите страницу")
			return
		}
	}
	opts := s.core.Snapshot()
	if opts == nil {
		helpers.WriteError(w, 503, "unavailable", "Сервис запускается")
		return
	}
	ctx := r.Context()
	var result any
	if strings.HasSuffix(r.URL.Path, "/safety") || strings.HasSuffix(r.URL.Path, "/note") {
		var in socialusecase.Input
		if helpers.DecodeJSON(w, r, &in) != nil {
			err = socialusecase.ErrInvalid
		} else if strings.HasSuffix(r.URL.Path, "/note") {
			err = s.core.Note(ctx, id, in)
		} else {
			err = s.core.Safety(ctx, id, opts, in)
		}
		result = object{"ok": err == nil}
	} else if strings.HasSuffix(r.URL.Path, "/weekly") {
		if r.Method == "POST" {
			var in socialusecase.Input
			if decodeWeeklyAction(w, r, &in) != nil {
				err = socialusecase.ErrInvalid
			} else {
				err = s.core.Act(ctx, id, opts, in)
			}
		}
		if err == nil {
			result, err = s.core.Weekly(ctx, id, opts, r.URL.Query().Get("id"))
		}
	} else if !opts.Flag(id, "settings") {
		err = socialusecase.ErrForbidden
	} else {
		if r.Method == "PATCH" {
			var changes object
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&changes) != nil {
				err = socialusecase.ErrInvalid
			} else {
				err = s.core.Save(ctx, id, opts, r.PathValue("section"), changes)
			}
		}
		if err == nil {
			result, err = s.core.Settings(ctx, id, opts)
		}
	}
	if err != nil {
		if status, message, ok := socialusecase.ProblemDetails(err); ok {
			code := http.StatusInternalServerError
			switch status {
			case domain.SocialInvalid:
				code = http.StatusBadRequest
			case domain.SocialForbidden:
				code = http.StatusForbidden
			case domain.SocialStale:
				code = http.StatusConflict
			case domain.SocialRateLimited:
				code = http.StatusTooManyRequests
			}
			helpers.WriteError(w, code, "social_error", message)
		} else if errors.Is(err, pgx.ErrNoRows) {
			helpers.WriteError(w, 404, "not_found", "Запись недоступна")
		} else {
			helpers.WriteInternalError(w, "social", err)
		}
		return
	}
	helpers.WriteJSON(w, 200, result)
}
